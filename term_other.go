//go:build !(linux || darwin || freebsd)

package main

import "os"

func terminalSize(*os.File) (width int, ok bool) { return 0, false }
