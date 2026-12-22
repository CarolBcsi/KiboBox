//go:build !windows

package wallpaper

func ListMonitors() ([]MonitorInfo, error) {
	return nil, ErrUnsupportedPlatform
}

func FindWorkerW() (hwnd uintptr, topo WorkerTopology, err error) {
	return 0, TopologyUnknown, ErrUnsupportedPlatform
}

func AttachToDesktop(childHWND, parentHWND uintptr, mon MonitorInfo, topo WorkerTopology) error {
	return ErrUnsupportedPlatform
}

func RefreshDesktopAfterExit() {}
