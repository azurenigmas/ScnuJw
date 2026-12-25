<div align="center">

<img src="website/assets/scnujw-mark.svg" alt="ScnuJw Icon" width="64" height="64">

# ScnuJw

**华南师范大学教务与砺儒云原生 Android 客户端**

![Version](https://img.shields.io/badge/Version-1.0.0-111318?style=flat-square)
![Platform](https://img.shields.io/badge/Android-8.0%2B-111318?style=flat-square)
![Size](https://img.shields.io/badge/APK-2.97%20MB-111318?style=flat-square)
![Architecture](https://img.shields.io/badge/Architecture-Local%20Only-111318?style=flat-square)
![Backend](https://img.shields.io/badge/Backend-None-111318?style=flat-square)

[下载正式版](../../releases/latest) &nbsp;&middot;&nbsp; [项目主页](https://azurenigmas.github.io/ScnuJw/) &nbsp;&middot;&nbsp; [功能概览](#功能概览) &nbsp;&middot;&nbsp; [本地编译](#本地编译) &nbsp;&middot;&nbsp; [项目海报](docs/poster/scnujw-poster.png)

</div>

<br>

<p align="center">
  <img src="docs/assets/readme-hero.png" alt="ScnuJw 界面总览：浅色课表、深暮成绩与砺儒云离线缓存" width="100%">
</p>

> ScnuJw 是个人实验和练手项目，与华南师范大学官方无关。项目不再持续维护，后续随缘更新。欢迎 Fork，按自己的需要改造成自己的版本。
>
> 功能表以 `main` 分支源码为准，已发布 APK 的功能以对应版本为准。

---

ScnuJw 是一个面向华南师范大学（SCNU）学生的原生 Android 客户端。应用直接访问学校服务，整合课表、成绩、考试、学业进度、校务行电子证明和砺儒云（Moodle）。已缓存的课表、成绩、考试和砺儒云列表可离线查看。

---

## 原则与取舍

这个项目按几个简单的前提来写：

- **纯本地，无自建后端**  
  查课表、看成绩、收课件只是手机和学校服务器之间的事，不需要多一道第三方中转。不搭自有服务端，也就没有额外的单点故障、隐私中转风险，也不存在“服务器开服一年”之类的使用期限——只要学校接口没变，应用就能继续用。

- **源码公开**  
  可在仓库中核对请求地址、凭证存储和日志处理。

- **无白名单与准入限制**  
  没有设备白名单，不需要提交设备 ID 等审批，也没有远程功能开关。安装好就能直接登录使用。

- **只做教务与课程相关的功能**  
  不往教务客户端里硬塞与学业无关的 AI 聊天框或其他鸡肋模块，更不为了凑这类功能去额外引入一台本没必要存在的服务器。

- **在意界面与包体**  
  不想直接套一层默认组件模板交差，也没必要把一个工具软件做成几十兆的臃肿安装包。界面做了基础整理，字体与依赖也按需裁剪，正式版安装包不足 3 MB。

---

## 功能概览

| 模块 | 说明 |
| :--- | :--- |
| **课表** | 按周和节次浏览，查看课程详情，导出 `.ics` 日历或教务 PDF |
| **成绩** | 按学期查询，查看加权绩点、成绩组成和第二类课成绩 |
| **考试** | 显示考试时间、校区、考场与座位号，本地缓存，断网可看 |
| **学业进度** | 查看毕业学分、培养方案各模块及课程修读明细 |
| **砺儒云（Moodle）** | 查看公告、课件和作业状态，原位展开作业说明，下载课件与作业附件 |
| **电子证明** | 在功能页「教务服务」及成绩/学业页查看校务行成绩单、证明和申请记录，预览并下载可用文件 |
| **教材信息** | 按学期查看课程指定教材的名称、版本/版次、作者、出版社与 ISBN 等基础信息（只读，不提供预订渠道） |
| **收件箱** | 查看教务待阅、已阅消息和选课筛选结果。本机查看状态单独保存 |
| **选课与抢课** | 当前版本不提供选课、抢课相关服务，未来也不会开发此类功能 |
| **评教** | 在功能页「教务服务」原生查看评价课程、编辑表单、保存和确认提交 |
| **桌面小组件** | 整周课表（4×4 分时段与全天全景）、今日课表自适应（4×1 / 2×2 / 4×2 自由缩放，课后自动预告明日）、考程与作业（临期赤陶高亮） |
| **后台同步** | Room 缓存已同步的数据。联网时由 WorkManager 按 30 分钟周期调度并支持前台陈旧自动刷新，成绩/调停课、截止提醒、砺儒云分通道推送 |

---

## 桌面小组件与本地架构

<p align="center">
  <img src="docs/assets/readme-widgets.png" alt="ScnuJw 桌面小组件矩阵与四路 HTTPS 纯本地直连架构" width="100%">
</p>

### 数据同步

- 登录成功后同步一次本学期数据。在「我的」点同步按钮可手动刷新。
- 后台通过 WorkManager 按 30 分钟周期调度。任务需要网络连接和已保存的登录凭据，实际执行时间由 Android 决定，省电模式下可能延后。
- 每次砺儒云同步会用本机加密保存的 `wstoken` 直接调用学校 Moodle 的 REST 接口，查询当前课程及其作业、测验、公告和课件，再写入本地缓存。后续同步复用已有令牌，遇到接口明确返回令牌无效时会尝试重新获取并重试。主动退出登录会清除本机保存的令牌。

### 界面与交互

- 界面使用系统无衬线字体，成绩和时间等数值使用等宽数字样式，全局图标统一采用 Kubai Icons 矢量路径。
- 支持浅色、深暮与跟随系统三种外观模式；卡片原位展开，详情收回时切回卡片预览，浮层适配 Android 预测性返回。

---

## 网络与安全

### 请求路径

业务请求通过 HTTPS 直接发往学校服务：

```text
客户端 ──HTTPS──▶ jwxt.scnu.edu.cn        （正方教务）
客户端 ──HTTPS──▶ sso.scnu.edu.cn         （统一身份认证）
客户端 ──HTTPS──▶ moodle.scnu.edu.cn      （砺儒云）
客户端 ──HTTPS──▶ certificate.scnu.edu.cn （校务行）
```

正式版通过 GitHub Releases（及国内 CDN 静态清单回退）检查更新，APK 下载优先走国内加速镜像并强制校验大小与 SHA-256 摘要，失败时自动回退直连。

### 安全细节

- **禁止明文流量**：在 `AndroidManifest.xml` 中显式设置 `usesCleartextTraffic="false"`，不使用明文 HTTP 传输任何数据。
- **本机加密与无备份**：登录账号、密码、砺儒云令牌和会话 Cookie 保存在 `EncryptedSharedPreferences`。本地课件缓存中可能包含带下载令牌的链接。电子证明鉴权令牌驻留进程内存，应用禁用系统备份。
- **日志边界**：调试包会对部分接口生成本机诊断日志并遮盖已知凭据。响应内容仍可能包含学业数据，正式包关闭这项诊断记录。

---

## 安装与构建

### 下载安装

前往 [Releases](../../releases) 下载正式版 `app-release.apk`。若已安装同包名、同签名的正式版，直接覆盖安装新版即可保留应用数据和本机登录凭据。

| 构建类型 | 包名 | 说明 |
| :--- | :--- | :--- |
| 正式版（Release） | `com.azur.scnujw` | 正式签名包，开启代码与资源缩减（约 2.97 MB），关闭诊断日志 |
| 调试版（Debug） | `com.azur.scnujw.debug` | 可与正式版并存，各自独立保存登录态与本地缓存 |

首次从调试版换到正式版，需要在正式版登录一次。调试版请用之后构建的调试包更新。

> 系统要求：Android 8.0 (API 26) 及以上。

### 本地编译

准备 JDK 17 和 Android SDK 37.2，使用仓库提供的 Gradle Wrapper：

```bash
git clone https://github.com/azurenigmas/ScnuJw.git
cd ScnuJw
./gradlew :app:assembleDebug
```

Windows 也可运行 `gradlew.bat :app:assembleDebug`。构建正式包需要在本机 `local.properties` 或环境变量中配置签名信息。

**主要技术栈**：Kotlin · Jetpack Compose · Room · WorkManager · OkHttp · Jsoup · Haze / AndroidLiquidGlass

---

## 视觉海报

<details>
<summary>展开查看项目设计海报（HTML 源码见 <code>docs/poster/scnujw-poster.html</code>）</summary>
<br>
<p align="center">
  <img src="docs/poster/scnujw-poster.png" alt="ScnuJw 极简设计海报" width="640">
</p>
</details>

---

## 说明

- 本项目由学生个人开发，与华南师范大学官方无关。
- 仓库公开源码，当前未附项目许可证。
