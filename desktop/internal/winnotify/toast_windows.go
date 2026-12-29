//go:build windows

package winnotify

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"github.com/azurenigmas/scnujw/desktop/internal/notify"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	roInitMultithreaded = 1
	sOK                 = 0
	sFalse              = 1
	rpcEChangedMode     = 0x80010106

	classXmlDocument              = "Windows.Data.Xml.Dom.XmlDocument"
	classToastNotification        = "Windows.UI.Notifications.ToastNotification"
	classToastNotificationManager = "Windows.UI.Notifications.ToastNotificationManager"

	// WinRT vtable indices (IUnknown: 0..2, IInspectable: 3..5).
	ixmlDocIOLoadXml                 = 6
	itoastFactoryCreateNotification  = 6
	itoast2PutTag                    = 6
	itoast2PutGroup                  = 8
	itoastMgrCreateNotifierWithId    = 7
	itoastNotifierShow               = 6
	itoastMgr2GetHistory            = 6
	itoastHistoryRemoveGroupedTagId = 8
	itoastHistoryClearWithId        = 12
)

var (
	combaseOnce sync.Once
	combaseErr  error
	rt          *winrtProcs
)

type winrtProcs struct {
	roInitialize           *windows.LazyProc
	roUninitialize         *windows.LazyProc
	roActivateInstance     *windows.LazyProc
	roGetActivationFactory *windows.LazyProc
	winCreateString        *windows.LazyProc
	winDeleteString        *windows.LazyProc

	iidXmlDocumentIO             windows.GUID
	iidToastNotificationFactory  windows.GUID
	iidToastNotification2        windows.GUID
	iidToastNotificationManager  windows.GUID
	iidToastNotificationManager2 windows.GUID
}

func loadWinRT() (*winrtProcs, error) {
	combaseOnce.Do(func() {
		combase := windows.NewLazySystemDLL("combase.dll")
		if err := combase.Load(); err != nil {
			combaseErr = fmt.Errorf("winnotify: load combase.dll: %w", err)
			return
		}
		p := &winrtProcs{
			roInitialize:           combase.NewProc("RoInitialize"),
			roUninitialize:         combase.NewProc("RoUninitialize"),
			roActivateInstance:     combase.NewProc("RoActivateInstance"),
			roGetActivationFactory: combase.NewProc("RoGetActivationFactory"),
			winCreateString:        combase.NewProc("WindowsCreateString"),
			winDeleteString:        combase.NewProc("WindowsDeleteString"),
		}
		var err error
		if p.iidXmlDocumentIO, err = windows.GUIDFromString("{6CD0E74E-EE65-4489-9EBF-CA43E87BA637}"); err != nil {
			combaseErr = err
			return
		}
		if p.iidToastNotificationFactory, err = windows.GUIDFromString("{04124B20-82C6-4229-B109-FD9ED4662B53}"); err != nil {
			combaseErr = err
			return
		}
		if p.iidToastNotification2, err = windows.GUIDFromString("{9DFB9FD1-143A-490E-90BF-B9FBA7132DE7}"); err != nil {
			combaseErr = err
			return
		}
		if p.iidToastNotificationManager, err = windows.GUIDFromString("{50AC103F-D235-4598-BBEF-98FE4D1A3AD4}"); err != nil {
			combaseErr = err
			return
		}
		if p.iidToastNotificationManager2, err = windows.GUIDFromString("{7AB93C52-0E48-4750-BA9D-1A4113981847}"); err != nil {
			combaseErr = err
			return
		}
		rt = p
	})
	return rt, combaseErr
}

// EnsureAUMID registers the AppUserModelID under HKCU so Windows Toast Center
// attributes notifications to ScnuJw without requiring MSIX packaging.
func EnsureAUMID(aumid, displayName, iconPath string) error {
	aumid = strings.TrimSpace(aumid)
	if aumid == "" {
		aumid = AUMID
	}
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		displayName = DisplayName
	}

	keyPath := `Software\Classes\AppUserModelId\` + aumid
	key, _, err := registry.CreateKey(registry.CURRENT_USER, keyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("winnotify: create AUMID key %q: %w", keyPath, err)
	}
	defer key.Close()

	if err := key.SetStringValue("DisplayName", displayName); err != nil {
		return fmt.Errorf("winnotify: set DisplayName: %w", err)
	}
	if err := key.SetDWordValue("ShowInSettings", 1); err != nil {
		return fmt.Errorf("winnotify: set ShowInSettings: %w", err)
	}
	if iconPath = strings.TrimSpace(iconPath); iconPath != "" {
		if err := key.SetStringValue("IconUri", iconPath); err != nil {
			return fmt.Errorf("winnotify: set IconUri: %w", err)
		}
	}
	return nil
}

type toastIdentity struct {
	tag   string
	group string
}

// Notifier sends native Windows 10/11 Toast notifications via WinRT COM APIs
// without spawning powershell.exe or external subprocesses.
type Notifier struct {
	opts Options

	mu   sync.Mutex
	sent map[string]toastIdentity
}

var _ notify.Backend = (*Notifier)(nil)

func New(opts Options) (*Notifier, error) {
	opts = opts.withDefaults()
	if _, err := loadWinRT(); err != nil {
		return nil, err
	}
	if err := EnsureAUMID(opts.AUMID, opts.DisplayName, opts.IconPath); err != nil {
		return nil, err
	}
	return &Notifier{
		opts: opts,
		sent: make(map[string]toastIdentity),
	}, nil
}

func (n *Notifier) Name() string { return "winnotify" }

func (n *Notifier) Send(ctx context.Context, msg notify.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p, err := loadWinRT()
	if err != nil {
		return err
	}

	xmlPayload := BuildToastXML(msg)
	tag := toastTag(msg.ID)
	group := toastGroup(msg.Group, msg.Kind)

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := p.roInitialize.Call(roInitMultithreaded)
	if hr == sOK || hr == sFalse {
		defer p.roUninitialize.Call()
	} else if uint32(hr) != rpcEChangedMode {
		return hresultErr("RoInitialize", hr)
	}

	// 1. Activate Windows.Data.Xml.Dom.XmlDocument and load Toast XML.
	hXmlClass, err := p.newHString(classXmlDocument)
	if err != nil {
		return err
	}
	defer p.deleteHString(hXmlClass)

	var xmlDoc uintptr
	hr, _, _ = p.roActivateInstance.Call(hXmlClass, uintptr(unsafe.Pointer(&xmlDoc)))
	if failed(hr) {
		return hresultErr("RoActivateInstance(XmlDocument)", hr)
	}
	defer release(xmlDoc)

	xmlDocIO, err := queryInterface(xmlDoc, &p.iidXmlDocumentIO)
	if err != nil {
		return fmt.Errorf("winnotify: QueryInterface(IXmlDocumentIO): %w", err)
	}
	defer release(xmlDocIO)

	hXML, err := p.newHString(xmlPayload)
	if err != nil {
		return err
	}
	defer p.deleteHString(hXML)

	if hr = comCall(xmlDocIO, ixmlDocIOLoadXml, hXML); failed(hr) {
		return hresultErr("IXmlDocumentIO.LoadXml", hr)
	}

	// 2. Create ToastNotification from XML document.
	hToastClass, err := p.newHString(classToastNotification)
	if err != nil {
		return err
	}
	defer p.deleteHString(hToastClass)

	var toastFactory uintptr
	hr, _, _ = p.roGetActivationFactory.Call(
		hToastClass,
		uintptr(unsafe.Pointer(&p.iidToastNotificationFactory)),
		uintptr(unsafe.Pointer(&toastFactory)),
	)
	if failed(hr) {
		return hresultErr("RoGetActivationFactory(ToastNotification)", hr)
	}
	defer release(toastFactory)

	var toast uintptr
	if hr = comCall(toastFactory, itoastFactoryCreateNotification, xmlDoc, uintptr(unsafe.Pointer(&toast))); failed(hr) {
		return hresultErr("IToastNotificationFactory.CreateToastNotification", hr)
	}
	defer release(toast)

	// 3. Assign Tag and Group for replacement / dismissal (best-effort if IToastNotification2 available).
	if toast2, err := queryInterface(toast, &p.iidToastNotification2); err == nil {
		defer release(toast2)
		if tag != "" {
			if hTag, err := p.newHString(tag); err == nil {
				_ = comCall(toast2, itoast2PutTag, hTag)
				p.deleteHString(hTag)
			}
		}
		if group != "" {
			if hGroup, err := p.newHString(group); err == nil {
				_ = comCall(toast2, itoast2PutGroup, hGroup)
				p.deleteHString(hGroup)
			}
		}
	}

	// 4. Create ToastNotifier for AUMID and show notification.
	hMgrClass, err := p.newHString(classToastNotificationManager)
	if err != nil {
		return err
	}
	defer p.deleteHString(hMgrClass)

	var mgr uintptr
	hr, _, _ = p.roGetActivationFactory.Call(
		hMgrClass,
		uintptr(unsafe.Pointer(&p.iidToastNotificationManager)),
		uintptr(unsafe.Pointer(&mgr)),
	)
	if failed(hr) {
		return hresultErr("RoGetActivationFactory(ToastNotificationManager)", hr)
	}
	defer release(mgr)

	hAppID, err := p.newHString(n.opts.AUMID)
	if err != nil {
		return err
	}
	defer p.deleteHString(hAppID)

	var notifier uintptr
	if hr = comCall(mgr, itoastMgrCreateNotifierWithId, hAppID, uintptr(unsafe.Pointer(&notifier))); failed(hr) {
		return hresultErr("CreateToastNotifierWithId", hr)
	}
	defer release(notifier)

	if hr = comCall(notifier, itoastNotifierShow, toast); failed(hr) {
		return hresultErr("IToastNotifier.Show", hr)
	}

	if msg.ID != "" {
		n.mu.Lock()
		n.sent[msg.ID] = toastIdentity{tag: tag, group: group}
		n.mu.Unlock()
	}
	return nil
}

func (n *Notifier) Close(id string) error {
	if id == "" {
		return nil
	}
	p, err := loadWinRT()
	if err != nil {
		return err
	}

	n.mu.Lock()
	ident, ok := n.sent[id]
	if ok {
		delete(n.sent, id)
	}
	n.mu.Unlock()
	if !ok {
		ident = toastIdentity{tag: toastTag(id), group: "default"}
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := p.roInitialize.Call(roInitMultithreaded)
	if hr == sOK || hr == sFalse {
		defer p.roUninitialize.Call()
	} else if uint32(hr) != rpcEChangedMode {
		return hresultErr("RoInitialize", hr)
	}

	history, err := p.getHistory()
	if err != nil {
		return err
	}
	defer release(history)

	hTag, err := p.newHString(ident.tag)
	if err != nil {
		return err
	}
	defer p.deleteHString(hTag)

	hGroup, err := p.newHString(ident.group)
	if err != nil {
		return err
	}
	defer p.deleteHString(hGroup)

	hAppID, err := p.newHString(n.opts.AUMID)
	if err != nil {
		return err
	}
	defer p.deleteHString(hAppID)

	if hr = comCall(history, itoastHistoryRemoveGroupedTagId, hTag, hGroup, hAppID); failed(hr) {
		return hresultErr("IToastNotificationHistory.RemoveGroupedTagWithId", hr)
	}
	return nil
}

func (n *Notifier) ClearAll() error {
	p, err := loadWinRT()
	if err != nil {
		return err
	}

	n.mu.Lock()
	clear(n.sent)
	n.mu.Unlock()

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := p.roInitialize.Call(roInitMultithreaded)
	if hr == sOK || hr == sFalse {
		defer p.roUninitialize.Call()
	} else if uint32(hr) != rpcEChangedMode {
		return hresultErr("RoInitialize", hr)
	}

	history, err := p.getHistory()
	if err != nil {
		return err
	}
	defer release(history)

	hAppID, err := p.newHString(n.opts.AUMID)
	if err != nil {
		return err
	}
	defer p.deleteHString(hAppID)

	if hr = comCall(history, itoastHistoryClearWithId, hAppID); failed(hr) {
		return hresultErr("IToastNotificationHistory.ClearWithId", hr)
	}
	return nil
}

func (p *winrtProcs) getHistory() (uintptr, error) {
	hMgrClass, err := p.newHString(classToastNotificationManager)
	if err != nil {
		return 0, err
	}
	defer p.deleteHString(hMgrClass)

	var mgr2 uintptr
	hr, _, _ := p.roGetActivationFactory.Call(
		hMgrClass,
		uintptr(unsafe.Pointer(&p.iidToastNotificationManager2)),
		uintptr(unsafe.Pointer(&mgr2)),
	)
	if failed(hr) {
		return 0, hresultErr("RoGetActivationFactory(ToastNotificationManager2)", hr)
	}
	defer release(mgr2)

	var history uintptr
	if hr = comCall(mgr2, itoastMgr2GetHistory, uintptr(unsafe.Pointer(&history))); failed(hr) {
		return 0, hresultErr("IToastNotificationManagerStatics2.get_History", hr)
	}
	return history, nil
}

func (p *winrtProcs) newHString(s string) (uintptr, error) {
	if s == "" {
		return 0, nil
	}
	u16 := utf16.Encode([]rune(s))
	var h uintptr
	hr, _, _ := p.winCreateString.Call(
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(len(u16)),
		uintptr(unsafe.Pointer(&h)),
	)
	if failed(hr) {
		return 0, hresultErr("WindowsCreateString", hr)
	}
	return h, nil
}

func (p *winrtProcs) deleteHString(h uintptr) {
	if h != 0 {
		_, _, _ = p.winDeleteString.Call(h)
	}
}

func failed(hr uintptr) bool {
	return int32(uint32(hr)) < 0
}

func hresultErr(op string, hr uintptr) error {
	return fmt.Errorf("winnotify: %s failed (HRESULT %#08x)", op, uint32(hr))
}

// native turns a non-Go-heap COM/WinRT address into an unsafe.Pointer
// without tripping go vet's unsafeptr check.
func native(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

//go:uintptrescapes
func comCall(obj uintptr, slot int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(native(obj))
	fn := *(*uintptr)(unsafe.Add(native(vtbl), slot*int(unsafe.Sizeof(uintptr(0)))))
	var a [8]uintptr
	a[0] = obj
	n := copy(a[1:], args)
	r, _, _ := syscall.SyscallN(fn, a[:n+1]...)
	return r
}

func queryInterface(obj uintptr, iid *windows.GUID) (uintptr, error) {
	if obj == 0 {
		return 0, fmt.Errorf("nil COM object")
	}
	var out uintptr
	if hr := comCall(obj, 0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out))); failed(hr) {
		return 0, hresultErr("QueryInterface", hr)
	}
	return out, nil
}

func release(obj uintptr) {
	if obj != 0 {
		comCall(obj, 2)
	}
}
