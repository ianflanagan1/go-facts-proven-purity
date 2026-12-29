// Package causes reads variables that impure code fills.
package causes

import "os"

var home = os.Getenv("HOME")

func Home() string { return home } // want `Home: mutable-ambient-read: example.com/loaded/causes.home, which its package's global initialization code fills: os.Getenv reads configuration via os.Getenv$`

func Caller() string { return Home() } // want `Caller: mutable-ambient-read: example.com/loaded/causes.home, which its package's global initialization code fills: os.Getenv reads configuration via example.com/loaded/causes.Home > os.Getenv$`
