# 招标信息采集器

Windows 桌面软件：按发布时间和招标分类，慢速采集全国公共资源交易平台上的招标信息，一条一条列在主界面，勾选哪个分类就只看哪一类。

**[下载安装包](https://github.com/bothen777-gif/zhaobiao-caiji/releases/latest/download/ZhaobiaoCaiji-Setup-1.0.0.exe)**（Windows 10/11 64 位）

![主界面（图中为测试用的示例数据）](docs/screenshot.png)

*图中为测试用的示例数据。*

## 功能

- 发布时间：当天、近三天、近十天、近一月、近三月或自定义（官网只提供最近一年）
- 招标分类：工程建设、政府采购、土地使用权、矿业权、国有产权等 11 类
- 按分类、信息类型、行业、地区多选筛选，支持标题搜索、收藏、未读
- 软件内看公告正文，也可打开发布网站原文
- 导出 Excel
- 暂停、关闭软件后可以接着采
- 可添加自选的官网列表页

## 说明

- 数据来自[全国公共资源交易平台](https://www.ggzy.gov.cn)。各地没有上传到该平台的公告采不到，信息以发布网站原文为准。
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
