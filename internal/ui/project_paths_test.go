package ui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	native "github.com/egoist/mygo/ui"
	"vela/internal/adapters/gitcli"
	"vela/internal/application"
	"vela/internal/domain"
)

func TestProjectPathCopy(t *testing.T) {
	const (
		rootName   = "测试 repo"
		folderName = "资料 目录"
		fileName   = "报告 final.txt"
		relative   = folderName + "/" + fileName
		menuLabel  = "Copy Path/Reference…"
	)
	dir := filepath.Join(t.TempDir(), rootName)
	if err := os.MkdirAll(filepath.Join(dir, folderName), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, folderName, fileName), []byte("Project path fixture\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	git := gitcli.New()
	if _, err := git.Initialize(ctx, dir, "main"); err != nil {
		t.Fatal(err)
	}
	repo, err := git.ReadRepository(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}

	for _, theme := range []string{"dark", "light"} {
		t.Run(theme, func(t *testing.T) {
			layout := application.DefaultLayout()
			layout.Dark = theme == "dark"
			layout.HideGit = true
			app := New(application.NewWorkspace(), layout)
			app.Model.Switch(app.installRepository(repo))
			app.ReadRepositoryFile = func(ctx context.Context, root, source string, file domain.File, done func(domain.File, error)) {
				resolved, err := git.ReadFile(ctx, root, source, file)
				done(resolved, err)
			}
			tt := native.NewTester(app.View, 1440, 900)
			folderLabel := "Project folder " + folderName
			rootLabel := "Project folder " + rootName
			absolute := filepath.Join(repo.Root, folderName, fileName)
			openMenu := func(label string) {
				t.Helper()
				if err := tt.RightClick(label); err != nil {
					t.Fatal(err)
				}
			}
			checkClipboard := func(want string) {
				t.Helper()
				if got := tt.Clipboard(); got != want {
					t.Fatalf("clipboard = %q, want %q", got, want)
				}
			}

			clickProjectTreeLabel(t, tt, "Project")
			clickProjectTreeLabel(t, tt, folderLabel)
			tt.Key(0, native.KeyRight)
			clickProjectTreeLabel(t, tt, relative)
			if !tt.Focused("Project tree") {
				t.Fatal("Project file click did not retain tree focus")
			}
			for _, item := range []struct {
				label string
				want  string
			}{
				{"Absolute Path", absolute},
				{"Path From Repository Root", relative},
				{"File Name", fileName},
			} {
				openMenu(relative)
				clickProjectTreeLabel(t, tt, menuLabel)
				if out := os.Getenv("VELA_SCREENSHOTS"); out != "" && item.label == "Absolute Path" {
					if err := os.MkdirAll(out, 0755); err != nil {
						t.Fatal(err)
					}
					writeScreenshot(t, tt, filepath.Join(out, "project-copy-path-"+theme+".png"))
				}
				clickProjectTreeLabel(t, tt, item.label)
				checkClipboard(item.want)
			}

			tt.Key(native.Cmd|native.Shift, native.KeyC)
			checkClipboard(absolute)
			clickProjectTreeLabel(t, tt, relative)
			clickProjectTreeLabel(t, tt, relative)
			if !tt.Focused("Source editor") {
				t.Fatal("Project file double-click did not focus the editor")
			}
			tt.SetClipboard("editor clipboard")
			tt.Key(native.Cmd|native.Shift, native.KeyC)
			checkClipboard("editor clipboard")

			clickProjectTreeLabel(t, tt, folderLabel)
			tt.Key(0, native.KeyContextMenu)
			tt.TypeKey(0, native.KeyC, "c")
			tt.Key(0, native.KeyRight)
			if !tt.HasText("Path From Repository Root") {
				t.Fatalf("keyboard did not open the path submenu: %v", tt.Menu())
			}
			tt.Key(0, native.KeyDown)
			tt.Key(0, native.KeyEnter)
			checkClipboard(folderName)
			if !tt.Focused("Project tree") {
				t.Fatal("keyboard menu choice did not restore tree focus")
			}
			tt.Key(native.Cmd|native.Shift, native.KeyC)
			checkClipboard(filepath.Join(repo.Root, folderName))
			openMenu(folderLabel)
			clickProjectTreeLabel(t, tt, menuLabel)
			tt.Key(0, native.KeyEscape)
			tt.Key(0, native.KeyEscape)
			if tt.Menu() != nil {
				t.Fatal("Escape did not close the Project context menu")
			}
			checkClipboard(filepath.Join(repo.Root, folderName))

			openMenu(rootLabel)
			if err := tt.ChooseMenuItem(menuLabel, "Path From Repository Root"); err == nil || !strings.Contains(err.Error(), "disabled") {
				t.Fatalf("root should have no nonempty relative path: %v", err)
			}
			checkClipboard(filepath.Join(repo.Root, folderName))
			if err := tt.ChooseMenuItem(menuLabel, "Absolute Path"); err != nil {
				t.Fatal(err)
			}
			checkClipboard(repo.Root)
			openMenu(rootLabel)
			if err := tt.ChooseMenuItem(menuLabel, "File Name"); err != nil {
				t.Fatal(err)
			}
			checkClipboard(rootName)

			tt.FailClipboard(errors.New("clipboard busy"))
			openMenu(relative)
			if err := tt.ChooseMenuItem(menuLabel, "File Name"); err != nil {
				t.Fatal(err)
			}
			checkClipboard(rootName)
			if !tt.HasText("Could not copy to clipboard") {
				t.Fatalf("clipboard failure status = %q", app.status)
			}
		})
	}
}
