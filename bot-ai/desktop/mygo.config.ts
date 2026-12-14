import branding from "../brand/brand.json" with { type: "json" };

if (typeof branding.name !== "string" || branding.name.trim() === "") {
  throw new Error("品牌配置的 name 不能为空");
}

/** 公开的 HTTPS 更新目录，本地普通构建可省略。 */
const updateURL = process.env.YQM_DESKTOP_UPDATE_URL?.trim();
/** 随包分发的验签公钥，私钥由 MyGo 从构建环境读取。 */
const updatePublicKey = process.env.YQM_DESKTOP_UPDATE_PUBLIC_KEY?.trim();
/** 发行说明文件路径，省略时由 MyGo 查找 Desktop 的 CHANGELOG.md。 */
const updateChangelog = process.env.YQM_DESKTOP_UPDATE_CHANGELOG?.trim();
if (Boolean(updateURL) !== Boolean(updatePublicKey)) {
  throw new Error("请同时配置 YQM_DESKTOP_UPDATE_URL 和 YQM_DESKTOP_UPDATE_PUBLIC_KEY");
}
if (updateURL && !process.env.MYGO_UPDATER_PRIVATE_KEY?.trim() && process.env.MYGO_CONFIG_COMMAND === "build") {
  throw new Error("启用应用内更新的构建需要 MYGO_UPDATER_PRIVATE_KEY");
}

/** MyGo 打包从共用配置读取显示名称，应用和 Linux 软件包标识沿用已发布的值。 */
export default {
  /** 应用包、可执行文件和系统入口使用的产品显示名称。 */
  name: branding.name,
  /** 已发布的应用标识，用于系统注册和同一应用的实例识别。 */
  identifier: "com.mygo.yqmbotdesktop",
  /** 安装产物和 Linux 包使用的稳定文件标识。 */
  slug: "yqm-desktop",
  /** 桌面壳的 Go 入口，路径相对于 Desktop 模块。 */
  main: "./cmd/yqm-desktop",
  /** 构建各平台原生图标的透明 PNG 源文件。 */
  icon: "internal/brand/assets/yqmtoat.png",
  /** MyGo 生成绑定的本地输出文件。 */
  bindings: ".mygo/mygo.ts",
  /** 打包前构建 Web，并将产物写入 MyGo 自动收集的资源目录。 */
  buildCommand: "npm --prefix ../web run build -- --outDir ../desktop/resources/web --emptyOutDir",
  /** 签发完整更新包并写入各平台的 MyGo 清单。 */
  ...(updateURL && updatePublicKey
    ? { updates: { url: updateURL, publicKey: updatePublicKey, deltas: 0, changelog: updateChangelog } }
    : {}),
};
