<img src="docs/icon.png" width="96" alt="图标：开标木槌">

# 招标信息采集器

Windows 桌面软件：按发布时间和招标分类，慢速采集全国公共资源交易平台和各地政府官网上的招标信息，一条一条列在主界面，勾选哪个分类就只看哪一类。

**[下载安装包](https://github.com/bothen777-gif/zhaobiao-caiji/raw/main/download/ZhaobiaoCaiji-Setup-1.3.5.exe)**（Windows 10/11 64 位）

**[下载 Win7 版](https://github.com/bothen777-gif/zhaobiao-caiji/raw/main/download/ZhaobiaoCaiji-Setup-Win7-1.3.5.exe)**（Windows 7 SP1 64 位，约 70 MB，自带浏览器内核）

![主界面（图中为测试用的示例数据）](docs/screenshot.png)

*图中为测试用的示例数据。*

## 功能

- 地区：全国、按省、按市，可以混着选；采集时和看结果时都能选
- 发布时间：当天、近三天、近十天、近一月、近三月或自选日期（最近一年内）
- 招标分类：工程施工、勘察设计、工程监理、设计施工总承包、设备材料、造价咨询检测，以及政府采购、土地使用权、矿业权、国有产权等，在主界面勾哪个就只列哪个
- 官网目录：约 8,800 个国家部委、省、市、县政府和部门官网（[portals.tsv](portals.tsv)、[catalog.json](catalog.json)），默认全选，可在软件里在线更新
- 目录里的官网由软件自己从首页找“招标采购”“通知公告”一类栏目，找到后记住；打不开、不让访问的自动跳过
- 要验证码的网站弹出网页，由使用者自己输入、查询，显示出来的公告自动收下；也可以选直接跳过
- 按信息类型、行业、采购单位筛选，标题搜索、收藏、未读、导出 Excel
- 软件内看公告正文，也可打开发布网站原文
- 几个网站重复发布的同一条公告只留一条；暂停、关闭软件后可以接着采
- 可添加自己想盯的网站，固定用慢速采

## 使用期限

第一次打开起免费使用三个月，之后需要注册。点左下角“注册”，把机器码发给作者索取注册码（一年、两年或终身），不用联网即可激活。没有注册时，已采到的信息仍可查看。

## 说明

- 数据来自[全国公共资源交易平台](https://www.ggzy.gov.cn)和目录里的各地官网，信息以发布网站原文为准。
- 收录不等于都能自动采到：有些官网的列表靠脚本加载、没有招标栏目或拒绝访问。软件不绕过验证码和访问限制，可在目录里点“打开网页”自己看。
- 工程施工、勘察设计、监理这些是按标题里的字判断的，标题没写清楚的可能分错；政府采购里的工程设计、施工、监理，在两个分类里都会列出来。
- 按市筛选时，公告属于哪个市是按发布网站和标题里的地名判断的，没有写地名的只归到省。
- 官网名单整理自 [forager-gov](https://github.com/jimmy-Smile-ltl/forager-gov) 的公开数据（`tools/portals.py`）。
- 官网要求输入验证码时，由使用者本人输入；提示访问频繁时，软件会自动等待。请合理控制采集量。
- 本软件是个人作品，与上述网站及其主办单位无关。
- 安装包没有数字签名，Windows 可能提示“已保护你的电脑”，点“更多信息”→“仍要运行”。
- 采集到的数据只保存在本机 `%LOCALAPPDATA%\ZhaobiaoCaiji`。

## 编译

需要 Go 1.24+ 和 NSIS，依赖已在 `vendor` 目录：

```sh
go test ./...
GOOS=windows GOARCH=amd64 go build -mod=vendor -trimpath -ldflags "-s -w -H windowsgui" -o build/ZhaobiaoCaiji.exe .
cd build && makensis -INPUTCHARSET UTF8 setup.nsi
```

Win7 版用 Go 1.20 和 Electron 22 编译，见 `win7/build.sh`。
