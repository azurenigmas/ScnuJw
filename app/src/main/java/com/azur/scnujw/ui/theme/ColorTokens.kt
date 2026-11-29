package com.azur.scnujw.ui.theme

import androidx.compose.ui.graphics.Color

/**
 * 三层景深色彩系统。
 *
 * 画布（CanvasBg）→ 主卡（CardSurface）→ 堆叠二 / 三层卡（StackSurface1 / StackSurface2）。
 * 全局禁止「纯白底 + 纯白卡」；三个标签页与二级页统一铺环境光（CanvasBg + 光斑），卡片用半透明 GlassRow。
 * 间距与圆角遵循 4.dp 网格与同心圆角公式：内圆角 = 外圆角 - 内边距。
 */
object ColorTokens {
    /** 画布底色：略压深的中性浅灰，与纯白卡片拉开层级，卡片边缘不再发虚。 */
    val CanvasBg = Color(0xFFF2F2F7)

    /** 开关开启态：深炭灰，替代纯黑。 */
    val SwitchOn = Color(0xFF2C2C2E)

    /** 主卡表面：纯白浮面，与画布拉开约 4% 面差。 */
    val CardSurface = Color(0xFFFFFFFF)

    /**
     * 环境光背景上的列表卡片：半透明白，不做实时模糊。环境光本身是柔和渐变，模糊前后几乎无差别，
     * 逐行模糊只增加开销；行身后也没有会滚过的内容需要模糊。
     */
    val GlassRow = Color.White.copy(alpha = 0.70f)

    /**
     * 玻璃卡片内的控件底（圆形按钮、标签、输入框）：中性半透明黑，叠在任何表面上都只压暗一档，
     * 不会像不透明灰底那样在半透明卡片上显出一块发灰的色块。叠在纯白上约等于 #F2F2F2。
     */
    val GlassControl = Color.Black.copy(alpha = 0.05f)

    /**
     * 弹出面板（课程详情、学期选择、开学校准、密钥输入）表面：catalog DialogContent 浅色 containerColor 色值，
     * 不透明度由 0.6 降到 0.4（Android 13+ 的玻璃下限），让身后的卡片与环境光透出来。
     */
    val GlassPanel = Color(0xFFFAFAFA).copy(alpha = 0.4f)

    /** 玻璃面板内的选中行底：中性半透明黑，比 [GlassControl] 深一档，代替纯黑实底。 */
    val GlassSelected = Color.Black.copy(alpha = 0.07f)

    /** 堆叠二层卡。 */
    val StackSurface1 = Color(0xFFECECE8)

    /** 堆叠三层卡。 */
    val StackSurface2 = Color(0xFFE2E2DD)

    /** 控件轨道 / 标签底色。 */
    val ControlTrack = Color(0xFFE9E9E5)

    /** 未激活书签。 */
    val TabInactive = Color(0xFFE6E6E1)

    /** 二级页圆形返回键底色。 */
    val ButtonMuted = Color(0xFFE8E8E4)

    /** 胶囊描边（学期选择器）。 */
    val ChipBorder = Color(0xFFDCDCD6)

    /** 文字墨黑。 */
    val TextPrimary = Color(0xFF111111)

    /** 次级文字。 */
    val TextSecondary = Color(0xFF636366)

    /** 弱辅助文字。 */
    val TextTertiary = Color(0xFF66666F)

    /** 元信息文字（学分 · 必修 · 考试）。 */
    val TextMeta = Color(0xFF71717A)

    /** 考场标签文字。 */
    val TextTag = Color(0xFF3F3F46)

    /** 通透发丝线（0.5.dp）。 */
    val Hairline = Color.Black.copy(alpha = 0.07f)

    /** 更弱的列表分隔线。 */
    val HairlineSoft = Color.Black.copy(alpha = 0.05f)

    /** 卡片描边。 */
    val CardStroke = Color.Black.copy(alpha = 0.06f)

    /** 临期强调色：仅用于截止 ≤ 48 小时的作业提醒。 */
    val UrgentAccent = Color(0xFFC2410C)

    /** 待批改弱化圆点。 */
    val PendingDot = Color(0xFFC4C4C8)

    /** 危险操作（退出登录 / 未绑定）。 */
    val Danger = Color(0xFFC62828)
}
