//go:build windows && embed_web

package main

import (
	_ "embed"
	"fmt"
	"bunnytrade/logger"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

//go:embed assets/tray_icon.png
var trayIconPNG []byte

var (
	modKernel32 = windows.NewLazySystemDLL("kernel32.dll")
	modUser32   = windows.NewLazySystemDLL("user32.dll")
	modShell32  = windows.NewLazySystemDLL("shell32.dll")

	procCreateMutexW              = modKernel32.NewProc("CreateMutexW")
	procGetUserDefaultUILanguage  = modKernel32.NewProc("GetUserDefaultUILanguage")
	procMessageBoxW               = modUser32.NewProc("MessageBoxW")
	procCreateIconFromResourceEx  = modUser32.NewProc("CreateIconFromResourceEx")
	procLoadIconW                 = modUser32.NewProc("LoadIconW")
	procLoadCursorW               = modUser32.NewProc("LoadCursorW")
	procRegisterClassExW          = modUser32.NewProc("RegisterClassExW")
	procCreateWindowExW           = modUser32.NewProc("CreateWindowExW")
	procDestroyWindow             = modUser32.NewProc("DestroyWindow")
	procDefWindowProcW            = modUser32.NewProc("DefWindowProcW")
	procPostQuitMessage           = modUser32.NewProc("PostQuitMessage")
	procGetMessageW               = modUser32.NewProc("GetMessageW")
	procTranslateMessage          = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW          = modUser32.NewProc("DispatchMessageW")
	procPostMessageW              = modUser32.NewProc("PostMessageW")
	procRegisterWindowMessageW    = modUser32.NewProc("RegisterWindowMessageW")
	procCreatePopupMenu           = modUser32.NewProc("CreatePopupMenu")
	procAppendMenuW               = modUser32.NewProc("AppendMenuW")
	procSetMenuDefaultItem        = modUser32.NewProc("SetMenuDefaultItem")
	procDestroyMenu               = modUser32.NewProc("DestroyMenu")
	procGetCursorPos              = modUser32.NewProc("GetCursorPos")
	procSetForegroundWindow       = modUser32.NewProc("SetForegroundWindow")
	procTrackPopupMenu            = modUser32.NewProc("TrackPopupMenu")
	procShellNotifyIconW          = modShell32.NewProc("Shell_NotifyIconW")
)

const (
	wsOverlappedWindow = 0x00CF0000

	wmNull            = 0x0000
	wmDestroy         = 0x0002
	wmClose           = 0x0010
	wmQueryEndSession = 0x0011
	wmEndSession      = 0x0016
	wmContextMenu     = 0x007B
	wmCommand         = 0x0111
	wmApp             = 0x8000
	wmTrayCallback    = wmApp + 1
	wmLButtonDblClk   = 0x0203
	wmRButtonUp       = 0x0205

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004
	nifInfo    = 0x00000010

	niifInfo    = 0x00000001
	niifNoSound = 0x00000010

	mfString    = 0x00000000
	mfGrayed    = 0x00000001
	mfSeparator = 0x00000800

	tpmLeftAlign   = 0x0000
	tpmBottomAlign = 0x0020
	tpmRightButton = 0x0002

	mbOK          = 0x00000000
	mbYesNo       = 0x00000004
	mbIconError   = 0x00000010
	mbIconWarning = 0x00000030
	mbDefButton2  = 0x00000100
	mbTopMost     = 0x00040000
	idYes         = 6

	idiApplication = 32512
	idcArrow       = 32512

	cmdOpenWebUI  = 1001
	cmdOpenDir    = 1002
	cmdOpenLog    = 1003
	cmdStatusInfo = 1004
	cmdExitApp    = 1005
)

type winPoint struct {
	X int32
	Y int32
}

type winMsg struct {
	Hwnd    windows.Handle
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      winPoint
}

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     windows.Handle
	HIcon         windows.Handle
	HCursor       windows.Handle
	HbrBackground windows.Handle
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       windows.Handle
}

type notifyIconDataW struct {
	CbSize            uint32
	HWnd              windows.Handle
	UID               uint32
	UFlags            uint32
	UCallbackMessage  uint32
	HIcon             windows.Handle
	SzTip             [128]uint16
	DwState           uint32
	DwStateMask       uint32
	SzInfo            [256]uint16
	UTimeoutOrVersion uint32
	SzInfoTitle       [64]uint16
	DwInfoFlags       uint32
	GuidItem          windows.GUID
	HBalloonIcon      windows.Handle
}

type trayStrings struct {
	openWebUI       string
	openWorkDir     string
	openLog         string
	activeTradersFn func(int) string
	exitApp         string
	startedTitle    string
	startedBody     string
	exitWarnTitle   string
	exitWarnBodyFn  func(count int, namesSummary string) string
}

type trayController struct {
	mu             sync.Mutex
	opts           standaloneTrayOptions
	strings        trayStrings
	hwnd           windows.Handle
	hIcon          windows.Handle
	taskbarCreated uint32
	exitDialogOpen bool
	nidRegistered  bool
}

var (
	activeTrayMu sync.Mutex
	activeTray   *trayController
)

func isStandaloneTrayMode() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("NOFX_NO_TRAY"))) {
	case "1", "true", "yes":
		return false
	default:
		return true
	}
}

func detectWindowsUILang() string {
	r0, _, _ := procGetUserDefaultUILanguage.Call()
	primary := uint16(r0) & 0x00FF
	switch primary {
	case 0x04:
		return "zh"
	case 0x11:
		return "ja"
	case 0x12:
		return "ko"
	default:
		return "en"
	}
}

func localizedTrayStrings(lang, url string) trayStrings {
	switch lang {
	case "zh":
		return trayStrings{
			openWebUI:   fmt.Sprintf("打开控制台 (%s)", url),
			openWorkDir: "打开运行目录",
			openLog:     "查看今日日志",
			activeTradersFn: func(n int) string {
				return fmt.Sprintf("运行中交易员: %d", n)
			},
			exitApp:      "退出 nofxold",
			startedTitle: "nofxold 已在后台运行",
			startedBody:  fmt.Sprintf("控制台地址：%s（右键托盘图标可管理或退出）", url),
			exitWarnTitle: "nofxold - 退出确认",
			exitWarnBodyFn: func(count int, namesSummary string) string {
				return fmt.Sprintf(
					"检测到仍有 %d 个交易员正在运行：%s\n\n"+
						"建议先在控制台网页中停止所有交易员，并自行管理交易所内已开仓的交易（退出程序不会自动平仓，开仓时已挂的止损单仍继续有效）。\n\n"+
						"确定要现在退出 nofxold 吗？",
					count, namesSummary,
				)
			},
		}
	case "ja":
		return trayStrings{
			openWebUI:   fmt.Sprintf("WebUI を開く (%s)", url),
			openWorkDir: "作業フォルダを開く",
			openLog:     "本日のログを開く",
			activeTradersFn: func(n int) string {
				return fmt.Sprintf("稼働中トレーダー: %d", n)
			},
			exitApp:      "nofxold を終了",
			startedTitle: "nofxold はバックグラウンドで稼働中",
			startedBody:  fmt.Sprintf("コンソール: %s（トレイアイコンを右クリックして操作）", url),
			exitWarnTitle: "nofxold - 終了確認",
			exitWarnBodyFn: func(count int, namesSummary string) string {
				return fmt.Sprintf(
					"現在 %d 件のトレーダーが稼働中です：%s\n\n"+
						"先に WebUI でトレーダーを停止し、取引所の保有ポジションはご自身で管理してください（プログラムを終了しても既存建玉は決済されず、設定済みのストップロス注文は有効のまま残ります）。\n\n"+
						"このまま nofxold を終了しますか？",
					count, namesSummary,
				)
			},
		}
	case "ko":
		return trayStrings{
			openWebUI:   fmt.Sprintf("웹 콘솔 열기 (%s)", url),
			openWorkDir: "작업 폴더 열기",
			openLog:     "오늘 로그 보기",
			activeTradersFn: func(n int) string {
				return fmt.Sprintf("실행 중인 트레이더: %d", n)
			},
			exitApp:      "nofxold 종료",
			startedTitle: "nofxold가 백그라운드에서 실행 중입니다",
			startedBody:  fmt.Sprintf("웹 콘솔: %s (트레이 아이콘 우클릭으로 제어)", url),
			exitWarnTitle: "nofxold - 종료 확인",
			exitWarnBodyFn: func(count int, namesSummary string) string {
				return fmt.Sprintf(
					"현재 %d개의 트레이더가 실행 중입니다: %s\n\n"+
						"먼저 웹 UI에서 실행 중인 트레이더를 중지하고 거래소의 기존 보유 포지션을 직접 관리해 주세요(프로그램을 종료해도 기존 포지션은 청산되지 않으며, 등록된 거래소 손절 주문은 유지됩니다).\n\n"+
						"지금 nofxold를 종료하시겠습니까?",
					count, namesSummary,
				)
			},
		}
	default:
		return trayStrings{
			openWebUI:   fmt.Sprintf("Open WebUI (%s)", url),
			openWorkDir: "Open Working Folder",
			openLog:     "Open Today's Log",
			activeTradersFn: func(n int) string {
				return fmt.Sprintf("Active Traders: %d", n)
			},
			exitApp:      "Exit nofxold",
			startedTitle: "nofxold is running in the tray",
			startedBody:  fmt.Sprintf("WebUI: %s (right-click the tray icon for options)", url),
			exitWarnTitle: "nofxold - Confirm Exit",
			exitWarnBodyFn: func(count int, namesSummary string) string {
				return fmt.Sprintf(
					"%d trader(s) are still running: %s\n\n"+
						"Please stop running traders in the WebUI first and manage any open exchange positions manually (exiting does not close existing positions; exchange-side stop-loss orders remain active).\n\n"+
						"Exit nofxold now anyway?",
					count, namesSummary,
				)
			},
		}
	}
}

func formatRunningTradersSummary(names []string) string {
	const maxDisplay = 5
	if len(names) == 0 {
		return ""
	}
	if len(names) <= maxDisplay {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s ... (+%d)", strings.Join(names[:maxDisplay], ", "), len(names)-maxDisplay)
}

func acquireSingleInstanceLock(url string) (func(), bool) {
	mutexName, err := windows.UTF16PtrFromString(`Local\nofxold_standalone_instance`)
	if err != nil {
		return func() {}, false
	}
	h, _, callErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(mutexName)))
	if h == 0 {
		return func() {}, false
	}
	handle := windows.Handle(h)
	if callErr == windows.ERROR_ALREADY_EXISTS {
		_ = windows.CloseHandle(handle)
		if url != "" {
			openBrowser(url)
		}
		return nil, true
	}
	return func() {
		_ = windows.CloseHandle(handle)
	}, false
}

func showStandaloneError(title, message string) {
	tPtr, _ := windows.UTF16PtrFromString(title)
	mPtr, _ := windows.UTF16PtrFromString(message)
	_, _, _ = procMessageBoxW.Call(
		0,
		uintptr(unsafe.Pointer(mPtr)),
		uintptr(unsafe.Pointer(tPtr)),
		mbOK|mbIconError|mbTopMost,
	)
}

func copyUTF16(dst []uint16, s string) {
	if len(dst) == 0 {
		return
	}
	encoded := windows.StringToUTF16(s)
	n := len(encoded) - 1 // exclude trailing NUL
	if n > len(dst)-1 {
		n = len(dst) - 1
	}
	copy(dst, encoded[:n])
	dst[n] = 0
}

func loadTrayIcon() windows.Handle {
	if len(trayIconPNG) > 0 {
		h, _, _ := procCreateIconFromResourceEx.Call(
			uintptr(unsafe.Pointer(&trayIconPNG[0])),
			uintptr(len(trayIconPNG)),
			1,
			0x00030000,
			32,
			32,
			0,
		)
		if h != 0 {
			return windows.Handle(h)
		}
	}
	h, _, _ := procLoadIconW.Call(0, uintptr(idiApplication))
	return windows.Handle(h)
}

func runStandaloneTray(opts standaloneTrayOptions) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	ctrl := &trayController{
		opts:    opts,
		strings: localizedTrayStrings(detectWindowsUILang(), opts.URL),
		hIcon:   loadTrayIcon(),
	}

	activeTrayMu.Lock()
	activeTray = ctrl
	activeTrayMu.Unlock()
	defer func() {
		activeTrayMu.Lock()
		if activeTray == ctrl {
			activeTray = nil
		}
		activeTrayMu.Unlock()
	}()

	className := windows.StringToUTF16Ptr("NofxoldTrayWindowClass")
	winTitle := windows.StringToUTF16Ptr("nofxold")
	taskbarMsgName := windows.StringToUTF16Ptr("TaskbarCreated")
	tbMsg, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(taskbarMsgName)))
	ctrl.taskbarCreated = uint32(tbMsg)

	var hInst windows.Handle
	r0, _, _ := modKernel32.NewProc("GetModuleHandleW").Call(0)
	hInst = windows.Handle(r0)

	cursor, _, _ := procLoadCursorW.Call(0, uintptr(idcArrow))
	wndProcPtr := windows.NewCallback(trayWndProc)

	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   wndProcPtr,
		HInstance:     hInst,
		HIcon:         ctrl.hIcon,
		HCursor:       windows.Handle(cursor),
		LpszClassName: className,
		HIconSm:       ctrl.hIcon,
	}
	if atom, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		return fmt.Errorf("RegisterClassExW failed: %v", err)
	}

	hwndRaw, _, err := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(winTitle)),
		wsOverlappedWindow,
		0, 0, 0, 0,
		0, 0, uintptr(hInst), 0,
	)
	if hwndRaw == 0 {
		return fmt.Errorf("CreateWindowExW failed: %v", err)
	}
	ctrl.hwnd = windows.Handle(hwndRaw)
	ctrl.addTrayIcon(true)
	defer ctrl.removeTrayIcon()

	stopWatch := make(chan struct{})
	defer close(stopWatch)
	if opts.ExternalQuitCh != nil {
		go func() {
			select {
			case <-opts.ExternalQuitCh:
				_, _, _ = procPostMessageW.Call(uintptr(ctrl.hwnd), wmClose, 0, 0)
			case <-stopWatch:
			}
		}()
	}

	var msg winMsg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
	return nil
}

func (c *trayController) addTrayIcon(withBalloon bool) {
	if c.hwnd == 0 {
		return
	}
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = c.hwnd
	nid.UID = 1
	nid.UFlags = nifMessage | nifIcon | nifTip
	nid.UCallbackMessage = wmTrayCallback
	nid.HIcon = c.hIcon
	copyUTF16(nid.SzTip[:], fmt.Sprintf("nofxold - %s", c.opts.URL))

	if withBalloon {
		nid.UFlags |= nifInfo
		nid.DwInfoFlags = niifInfo | niifNoSound
		copyUTF16(nid.SzInfoTitle[:], c.strings.startedTitle)
		copyUTF16(nid.SzInfo[:], c.strings.startedBody)
	}

	ok, _, _ := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
	if ok != 0 {
		c.nidRegistered = true
	}
}

func (c *trayController) removeTrayIcon() {
	if !c.nidRegistered || c.hwnd == 0 {
		return
	}
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = c.hwnd
	nid.UID = 1
	_, _, _ = procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
	c.nidRegistered = false
}

func (c *trayController) showContextMenu() {
	hMenuRaw, _, _ := procCreatePopupMenu.Call()
	if hMenuRaw == 0 {
		return
	}
	hMenu := windows.Handle(hMenuRaw)
	defer func() {
		_, _, _ = procDestroyMenu.Call(uintptr(hMenu))
	}()

	var runningCount int
	if c.opts.GetRunningTraders != nil {
		runningCount = len(c.opts.GetRunningTraders())
	}

	openUIText := windows.StringToUTF16Ptr(c.strings.openWebUI)
	openDirText := windows.StringToUTF16Ptr(c.strings.openWorkDir)
	openLogText := windows.StringToUTF16Ptr(c.strings.openLog)
	statusText := windows.StringToUTF16Ptr(c.strings.activeTradersFn(runningCount))
	exitText := windows.StringToUTF16Ptr(c.strings.exitApp)

	_, _, _ = procAppendMenuW.Call(uintptr(hMenu), mfString, cmdOpenWebUI, uintptr(unsafe.Pointer(openUIText)))
	_, _, _ = procSetMenuDefaultItem.Call(uintptr(hMenu), cmdOpenWebUI, 0)
	_, _, _ = procAppendMenuW.Call(uintptr(hMenu), mfSeparator, 0, 0)
	_, _, _ = procAppendMenuW.Call(uintptr(hMenu), mfString, cmdOpenDir, uintptr(unsafe.Pointer(openDirText)))
	_, _, _ = procAppendMenuW.Call(uintptr(hMenu), mfString, cmdOpenLog, uintptr(unsafe.Pointer(openLogText)))
	_, _, _ = procAppendMenuW.Call(uintptr(hMenu), mfSeparator, 0, 0)
	_, _, _ = procAppendMenuW.Call(uintptr(hMenu), mfString|mfGrayed, cmdStatusInfo, uintptr(unsafe.Pointer(statusText)))
	_, _, _ = procAppendMenuW.Call(uintptr(hMenu), mfSeparator, 0, 0)
	_, _, _ = procAppendMenuW.Call(uintptr(hMenu), mfString, cmdExitApp, uintptr(unsafe.Pointer(exitText)))

	var pt winPoint
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = procSetForegroundWindow.Call(uintptr(c.hwnd))
	_, _, _ = procTrackPopupMenu.Call(
		uintptr(hMenu),
		tpmBottomAlign|tpmLeftAlign|tpmRightButton,
		uintptr(pt.X),
		uintptr(pt.Y),
		0,
		uintptr(c.hwnd),
		0,
	)
	_, _, _ = procPostMessageW.Call(uintptr(c.hwnd), wmNull, 0, 0)
}

func (c *trayController) requestUserExit() {
	c.mu.Lock()
	if c.exitDialogOpen {
		c.mu.Unlock()
		return
	}
	c.exitDialogOpen = true
	c.mu.Unlock()

	defer func() {
		c.mu.Lock()
		c.exitDialogOpen = false
		c.mu.Unlock()
	}()

	var running []string
	if c.opts.GetRunningTraders != nil {
		running = c.opts.GetRunningTraders()
	}
	if len(running) > 0 {
		msg := c.strings.exitWarnBodyFn(len(running), formatRunningTradersSummary(running))
		tPtr := windows.StringToUTF16Ptr(c.strings.exitWarnTitle)
		mPtr := windows.StringToUTF16Ptr(msg)
		res, _, _ := procMessageBoxW.Call(
			uintptr(c.hwnd),
			uintptr(unsafe.Pointer(mPtr)),
			uintptr(unsafe.Pointer(tPtr)),
			mbYesNo|mbIconWarning|mbDefButton2|mbTopMost,
		)
		if res != idYes {
			return
		}
	}

	_, _, _ = procDestroyWindow.Call(uintptr(c.hwnd))
}

func (c *trayController) handleCommand(id uint16) {
	switch id {
	case cmdOpenWebUI:
		openBrowser(c.opts.URL)
	case cmdOpenDir:
		if c.opts.WorkDir != "" {
			openPath(c.opts.WorkDir)
		}
	case cmdOpenLog:
		logPath := logger.GetLogFilePath()
		if logPath != "" {
			if abs, err := filepath.Abs(logPath); err == nil {
				logPath = abs
			}
			openPath(logPath)
		} else if c.opts.WorkDir != "" {
			openPath(filepath.Join(c.opts.WorkDir, "data"))
		}
	case cmdExitApp:
		c.requestUserExit()
	}
}

func trayWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	activeTrayMu.Lock()
	ctrl := activeTray
	activeTrayMu.Unlock()

	if ctrl != nil && ctrl.taskbarCreated != 0 && uint32(msg) == ctrl.taskbarCreated {
		ctrl.addTrayIcon(false)
		return 0
	}

	switch uint32(msg) {
	case wmTrayCallback:
		if ctrl == nil {
			return 0
		}
		switch uint32(lParam) {
		case wmLButtonDblClk:
			openBrowser(ctrl.opts.URL)
		case wmRButtonUp, wmContextMenu:
			ctrl.showContextMenu()
		}
		return 0
	case wmCommand:
		if ctrl != nil {
			ctrl.handleCommand(uint16(wParam & 0xFFFF))
		}
		return 0
	case wmClose:
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0
	case wmQueryEndSession:
		return 1
	case wmEndSession:
		if wParam != 0 {
			_, _, _ = procDestroyWindow.Call(hwnd)
		}
		return 0
	case wmDestroy:
		if ctrl != nil {
			ctrl.removeTrayIcon()
		}
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}
