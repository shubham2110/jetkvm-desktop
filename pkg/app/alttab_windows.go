package app

/*
#cgo LDFLAGS: -luser32
#include <windows.h>

// State belongs to the hook's message-pump thread.
static __thread HWND target;
static __thread BOOL capturedTab;

static LRESULT CALLBACK tabHook(int code, WPARAM message, LPARAM data) {
    if (code == HC_ACTION && GetForegroundWindow() == target) {
        KBDLLHOOKSTRUCT *key = (KBDLLHOOKSTRUCT *)data;
        if (key->vkCode == VK_TAB && (capturedTab || (key->flags & LLKHF_ALTDOWN))) {
            BOOL up = (key->flags & LLKHF_UP) != 0;
            LPARAM bits = 1 | ((LPARAM)key->scanCode << 16);
            if (capturedTab) bits |= (LPARAM)1 << 30;
            if (up) bits |= (LPARAM)1 << 31;
            if (PostMessageW(target, up ? WM_KEYUP : WM_KEYDOWN, VK_TAB, bits)) {
                capturedTab = !up;
                return 1;
            }
        }
    }
    return CallNextHookEx(NULL, code, message, data);
}

static DWORD startHook(HHOOK *hook) {
    DWORD pid = 0;
    target = GetForegroundWindow();
    GetWindowThreadProcessId(target, &pid);
    if (!target || pid != GetCurrentProcessId()) return ERROR_INVALID_WINDOW_HANDLE;
    MSG msg;
    PeekMessageW(&msg, NULL, 0, 0, PM_NOREMOVE);
    capturedTab = FALSE;
    *hook = SetWindowsHookExW(WH_KEYBOARD_LL, tabHook, GetModuleHandleW(NULL), 0);
    return *hook ? ERROR_SUCCESS : GetLastError();
}

static void pumpHook(HHOOK hook) {
    MSG msg;
    while (GetMessageW(&msg, NULL, 0, 0) > 0) {
        TranslateMessage(&msg);
        DispatchMessageW(&msg);
    }
    UnhookWindowsHookEx(hook);
}
*/
import "C"

import (
	"runtime"
	"syscall"

	"github.com/lkarlslund/jetkvm-desktop/pkg/logging"
)

type altTabCapture struct {
	enabled bool
	thread  C.DWORD
	done    chan struct{}
}

func (c *altTabCapture) setEnabled(enabled bool) {
	if c.enabled == enabled {
		return
	}
	c.enabled = enabled
	if !enabled {
		if c.thread != 0 {
			C.PostThreadMessageW(c.thread, C.WM_QUIT, 0, 0)
			<-c.done
			c.thread = 0
		}
		return
	}
	ready := make(chan C.DWORD)
	c.done = make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(c.done)
		var hook C.HHOOK
		if errno := C.startHook(&hook); errno != 0 {
			log := logging.Subsystem("app")
			log.Warn().Err(syscall.Errno(errno)).Msg("could not capture Alt+Tab")
			ready <- 0
			return
		}
		ready <- C.GetCurrentThreadId()
		C.pumpHook(hook)
	}()
	c.thread = <-ready
}
