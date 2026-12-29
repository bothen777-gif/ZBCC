# 用 Windows 自带的无障碍接口读取窗口、点按钮，验证 WebView2 版
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes
$A = [Windows.Automation.AutomationElement]; $D = [Windows.Automation.TreeScope]::Descendants
function Find($name, $sec = 40) {
  for ($i = 0; $i -lt $sec * 2; $i++) {
    $p = Get-Process ZhaobiaoCaiji -ErrorAction SilentlyContinue | Where-Object { $_.MainWindowHandle -ne 0 -and $_.MainWindowTitle -notlike '*请在网页上操作*' } | Select-Object -First 1
    if ($p) {
      $all = $A::FromHandle($p.MainWindowHandle).FindAll($D, [Windows.Automation.Condition]::TrueCondition)
      foreach ($e in $all) { try { if ($e.Current.Name -like $name) { return $e } } catch {} }
    }
    Start-Sleep -Milliseconds 500
  }
  if ($all) { $all | ForEach-Object { $_.Current.Name } | Select-Object -First 40 | Out-Host }
  throw "界面上找不到：$name"
}
function Click($name) { (Find $name).GetCurrentPattern([Windows.Automation.InvokePattern]::Pattern).Invoke(); Start-Sleep 1 }
Write-Host '首页' (Find '还没有招标信息').Current.Name
Click '采集'; Write-Host (Find '*粗算要*').Current.Name; Find '安徽全省' | Out-Null
Click '官网目录'; Write-Host (Find '共 * 个，*').Current.Name
# 弹出一个真网页，看底部工具栏能不能认出公告
$V = [Windows.Automation.ValuePattern]::Pattern
Click '添加一个网站'; (Find '名称').GetCurrentPattern($V).SetValue('宿州市林业局'); (Find '网址').GetCurrentPattern($V).SetValue('https://lyj.ahsz.gov.cn/tzgg/index.html'); Click '保存'; Start-Sleep 2
Click '打开网页'
$bar = $null; $w = $null
for ($i = 0; $i -lt 120 -and !$bar; $i++) {
  Start-Sleep -Milliseconds 500
  foreach ($q in Get-Process ZhaobiaoCaiji) { $q.Refresh(); if ($q.MainWindowHandle -ne 0 -and $q.MainWindowTitle -like '*请在网页上操作*') { $w = $q } }
  if ($w) { foreach ($e in $A::FromHandle($w.MainWindowHandle).FindAll($D, [Windows.Automation.Condition]::TrueCondition)) { try { if ($e.Current.Name -match '认出 \d+ 条|没有认出|自动收下') { $bar = $e.Current.Name; break } } catch {} } }
}
if (!$bar) { throw "弹出网页没有工具栏，窗口：$($w.MainWindowTitle)" }
Write-Host '弹出网页' $w.MainWindowTitle '|' $bar
$w.CloseMainWindow() | Out-Null; if (!$w.WaitForExit(15000)) { throw '弹出的网页关不掉' }
Click '注册'; Write-Host (Find '现在免费使用*').Current.Name; Write-Host (Find '*本软件支持任何形式的修改和定制*').Current.Name (Find '13370927857').Current.Name (Find '加好友，索取试用注册码').Current.Name; Click '关闭'
(Get-Process ZhaobiaoCaiji | Where-Object MainWindowHandle -ne 0).CloseMainWindow() | Out-Null
Start-Sleep 5
if (Get-Process ZhaobiaoCaiji -ErrorAction SilentlyContinue) { throw '关窗后没有退出' }
Write-Host 'SMOKE OK'
