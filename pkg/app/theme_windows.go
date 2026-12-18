package app

import "golang.org/x/sys/windows/registry"

func detectSystemTheme() Theme {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return themeLight
	}
	defer key.Close()
	light, _, err := key.GetIntegerValue("AppsUseLightTheme")
	if err == nil && light == 0 {
		return themeDark
	}
	return themeLight
}
