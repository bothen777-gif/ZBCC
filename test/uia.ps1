# 用 Windows 自带的无障碍接口读取窗口、点按钮，验证 WebView2 版
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes
$A = [Windows.Automation.AutomationElement]; $D = [Windows.Automation.TreeScope]::Descendants
function Find($name, $sec = 40) {
  for ($i = 0; $i -lt $sec * 2; $i++) {
    $p = Get-Process ZhaobiaoCaiji -ErrorAction SilentlyContinue | Where-Object MainWindowHandle -ne 0 | Select-Object -First 1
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
Click '官网目录'; Write-Host (Find '共 * 个网站*').Current.Name; Click '取消'
Click '注册'; Write-Host (Find '现在免费使用*').Current.Name; Click '关闭'
(Get-Process ZhaobiaoCaiji | Where-Object MainWindowHandle -ne 0).CloseMainWindow() | Out-Null
Start-Sleep 5
if (Get-Process ZhaobiaoCaiji -ErrorAction SilentlyContinue) { throw '关窗后没有退出' }
Write-Host 'SMOKE OK'
