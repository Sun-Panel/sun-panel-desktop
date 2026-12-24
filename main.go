package main

import (
	_ "embed"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/hslr-s/sun-panel-desktop/internal/autostart"
	"github.com/hslr-s/sun-panel-desktop/internal/config"
	"github.com/hslr-s/sun-panel-desktop/internal/paths"
	"github.com/hslr-s/sun-panel-desktop/internal/server"
	"github.com/hslr-s/sun-panel-desktop/internal/ui"
)

//go:embed assets/logo.png
var logo []byte

//go:embed assets/tray_template.png
var trayIcon []byte

var desktopVersion = "dev"

func main() {
	background := flag.Bool("background", false, "start with the main window hidden")
	shutdown := flag.Bool("shutdown", false, "stop the background service and close the desktop application")
	cleanup := flag.Bool("cleanup", false, "stop the application and clear autostart, logs, caches, and downloaded versions")
	purge := flag.Bool("purge-data", false, "with --cleanup, also delete user data")
	bundle := flag.String("server-dir", "", "use a local Sun-Panel server bundle")
	version := flag.Bool("v", false, "print version and exit")
	flag.BoolVar(version, "version", false, "print version and exit")
	flag.Parse()
	if *purge && !*cleanup {
		log.Fatal("--purge-data requires --cleanup")
	}
	if *version {
		serverDir, err := resolveServerDir(*bundle)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("Sun-Panel Desktop %s\n", desktopVersion)
		if server := config.ServerBinaryVersion(serverDir); server != "" {
			fmt.Printf("Sun-Panel Server %s\n", server)
		}
		return
	}

	mygo.App.SetName("Sun-Panel Desktop")
	if *shutdown || *cleanup {
		timeout := time.AfterFunc(30*time.Second, func() { log.Fatal("timed out waiting for Sun-Panel Desktop to exit") })
		for !mygo.App.RequestSingleInstanceLock() {
			time.Sleep(100 * time.Millisecond)
		}
		timeout.Stop()
		if *cleanup {
			data, err := paths.Data()
			if err == nil {
				err = clean(data, *purge)
			}
			if err != nil {
				log.Fatal(err)
			}
		}
		return
	}
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	data, err := paths.Data()
	if err != nil {
		log.Fatal(err)
	}
	serverDir, err := resolveServerDir(*bundle)
	if err != nil {
		log.Fatal(err)
	}
	manager := &server.Manager{DataDir: data, BundleDir: serverDir}
	defer manager.Close()

	var window *mygo.Window
	var setup *mygo.Window
	var cleanupAfterQuit bool
	var purgeAfterQuit bool
	show := func() {
		target := window
		if setup != nil {
			target = setup
		}
		if target != nil {
			if runtime.GOOS == "darwin" {
				mygo.App.SetActivationPolicy(mygo.ActivationPolicyRegular)
			}
			target.Show()
			target.Focus()
		}
	}
	mygo.App.OnSecondInstance(func(args []string, _ string) {
		if slices.Contains(args, "--shutdown") || slices.Contains(args, "--cleanup") {
			mygo.App.Quit()
			return
		}
		show()
	})
	mygo.App.WhenReady(func() {
		hidden := *background || mygo.App.WasOpenedAtLogin()
		var tray *mygo.Tray
		trayMenu := func(language string) *mygo.Menu {
			showLabel, quitLabel := "显示主窗口", "退出"
			if language == "en" {
				showLabel, quitLabel = "Show main window", "Quit"
			}
			return mygo.NewMenu([]*mygo.MenuItem{
				{Label: showLabel, Click: func(*mygo.MenuItem, *mygo.Window) { show() }},
				{Label: quitLabel, Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
			})
		}
		launch := func(hidden, startServer bool) {
			window = ui.Window(manager, logo, desktopVersion, config.ServerVersion(serverDir), hidden, func(purge bool) {
				if err := autostart.Set(false); err != nil {
					ui.ShowError(window, err)
					return
				}
				cleanupAfterQuit, purgeAfterQuit = true, purge
				mygo.App.Quit()
			}, func(language string) {
				if tray != nil {
					tray.SetMenu(trayMenu(language))
				}
			})
			var trayErr error
			icon := logo
			if runtime.GOOS == "darwin" {
				icon = trayIcon
			}
			tray, trayErr = mygo.NewTray(mygo.TrayOptions{
				Icon: icon, IconIsTemplate: runtime.GOOS == "darwin", ToolTip: "Sun-Panel Desktop", Menu: trayMenu(config.Language(data)),
			})
			if trayErr != nil {
				log.Printf("create tray: %v", trayErr)
				show()
			} else {
				if hidden && runtime.GOOS == "darwin" {
					mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
				}
				window.OnClose(func(event *mygo.CloseEvent) {
					if !event.Quitting {
						event.PreventDefault()
						window.Hide()
						if runtime.GOOS == "darwin" {
							mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
						}
					}
				})
			}
			if startServer {
				go func() {
					if err := manager.Start(); err != nil {
						log.Print(err)
					}
				}()
			}
		}
		needsSetup, err := config.NeedsAdminSetup(data)
		if err != nil {
			log.Print(err)
			go func() {
				_, _ = mygo.Dialog.Message(mygo.MessageOptions{Type: mygo.MessageError, Message: err.Error()})
				mygo.RunOnMain(mygo.App.Quit)
			}()
			return
		}
		if needsSetup {
			setup = ui.SetupWindow(manager, func() {
				setup = nil
				launch(false, false)
				show()
			})
			return
		}
		launch(hidden, true)
	})
	if err := mygo.App.Run(); err != nil {
		log.Print(err)
	}
	manager.Close()
	if cleanupAfterQuit {
		if err := removeData(data, purgeAfterQuit); err != nil {
			log.Print(err)
		}
	}
}

func resolveServerDir(bundle string) (string, error) {
	if bundle == "" {
		exe, err := os.Executable()
		if err != nil {
			return "", err
		}
		bundle = paths.BundledServer(exe)
	}
	return filepath.Abs(bundle)
}

func clean(data string, purge bool) error {
	if err := autostart.Set(false); err != nil {
		return err
	}
	return removeData(data, purge)
}

func removeData(data string, purge bool) error {
	if purge {
		return os.RemoveAll(data)
	}
	for _, dir := range []string{"runtime", "versions"} {
		if err := os.RemoveAll(filepath.Join(data, dir)); err != nil {
			return err
		}
	}
	return nil
}
