package service

import "golang.org/x/sys/windows"

const needRights = "only an administrator can do this; open the terminal with \"Run as administrator\""

func elevated() bool { return windows.GetCurrentProcessToken().IsElevated() }

func own(string) error { return nil }

func KeepOwner(string) error { return nil }
