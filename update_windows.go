package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

const (
	updatePollTimer     = 3
	updateCheckTimer    = 4
	updateToastTimer    = 5
	updateToastDuration = 5000
	updateCheckInterval = 6 * 60 * 60 * 1000
	updateRestartTip    = "Перезапустить и установить обновление"
	updateDismissTip    = "Закрыть уведомление об обновлении"
)

type updateResult struct {
	stage *stagedUpdate
	err   error
}

type updateController struct {
	exe       string
	cancel    context.CancelFunc
	results   chan updateResult
	manual    bool
	status    string
	pending   *stagedUpdate
	toast     bool
	page      *updateInfo
	installed bool
	offset    int
}

type installedUpdate struct {
	updateInfo
	Directory string
	HelperPID int
	Error     string
}

func updateMarker(exe string) string { return exe + ".update-notes.json" }

func (d *desktop) beginUpdateCheck(manual bool) {
	state := &d.updates
	if !updatesAvailable() || state.exe == "" || state.results != nil || state.pending != nil {
		return
	}
	if !manual && !d.st.Config.AutoUpdate {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	state.cancel = cancel
	state.manual = manual
	state.status = "Проверка и загрузка обновлений…"
	state.results = make(chan updateResult, 1)
	results, exe := state.results, state.exe
	go func() {
		stage, err := checkForUpdate(ctx, githubClient(), exe, appVersion, updateRepository)
		if ctx.Err() != nil && stage != nil {
			stage.discard()
			stage = nil
		}
		results <- updateResult{stage, err}
	}()
	u("SetTimer", d.hwnd, updatePollTimer, 350, 0)
	d.invalidate()
}

func (d *desktop) pollUpdate() {
	state := &d.updates
	if state.results == nil {
		u("KillTimer", d.hwnd, updatePollTimer)
		return
	}
	select {
	case result := <-state.results:
		state.cancel()
		state.cancel, state.results = nil, nil
		u("KillTimer", d.hwnd, updatePollTimer)
		switch {
		case !state.manual && !d.st.Config.AutoUpdate:
			result.stage.discard()
			state.status = "Автообновление отключено."
		case result.err != nil:
			state.status = "Не удалось проверить обновления. " + result.err.Error()
			if state.manual {
				d.notify("Проверка обновлений не удалась", true)
			}
		case result.stage == nil:
			state.status = "Установлена актуальная версия."
			if state.manual {
				d.notify(state.status, false)
			}
		default:
			state.pending = result.stage
			state.status = "Версия " + result.stage.Version + " скачана."
			d.showUpdateToast()
		}
		d.invalidate()
	default:
	}
}

func (d *desktop) setAutoUpdate(enabled bool) {
	x := copyConfig(d.st.Config)
	x.AutoUpdate = enabled
	if !d.commit(x) {
		return
	}
	d.draft.AutoUpdate = enabled
	state := &d.updates
	if enabled {
		state.status = ""
		d.beginUpdateCheck(false)
	} else {
		state.manual = false
		d.stopUpdateCheck()
		u("KillTimer", d.hwnd, updatePollTimer)
		state.pending.discard()
		state.pending = nil
		d.hideUpdateToast()
		state.status = "Автообновление отключено."
	}
}

func (d *desktop) updateStatus() string {
	if !updatesAvailable() {
		return "Обновления доступны для сборок, опубликованных на GitHub."
	}
	if d.updates.status != "" {
		return d.updates.status
	}
	if !d.st.Config.AutoUpdate {
		return "Автообновление отключено."
	}
	return "Проверка при запуске и каждые 6 часов."
}

func (d *desktop) showPendingUpdate() {
	state := &d.updates
	if state.pending == nil {
		return
	}
	state.page = &state.pending.updateInfo
	state.installed = false
	state.offset = 0
	d.menu = nil
	d.invalidate()
}

func (d *desktop) dismissUpdatePage() {
	if d.updates.installed {
		_ = os.Remove(updateMarker(d.updates.exe))
	}
	d.updates.page = nil
	d.updates.installed = false
	d.updates.offset = 0
	d.invalidate()
}

func (d *desktop) stopUpdateCheck() {
	state := &d.updates
	if state.cancel != nil {
		state.cancel()
		result := <-state.results
		result.stage.discard()
		state.cancel, state.results = nil, nil
	}
}

func (d *desktop) closeWithUpdate(restart bool) {
	if !d.canClose() {
		return
	}
	state := &d.updates
	d.stopUpdateCheck()
	if state.pending != nil && (restart || d.st.Config.AutoUpdate) {
		if err := startInstaller(state.exe, state.pending, restart); err != nil {
			state.status = "Не удалось запустить обновление."
			if restart {
				d.ask("Не удалось начать установку обновления. Повторите попытку позже.\n"+err.Error(), 0x30)
				return
			}
			d.ask("Не удалось начать установку обновления. Программа закроется без изменений.", 0x30)
			state.pending.discard()
		}
		// After a successful start the installer owns the staging directory.
		state.pending = nil
	} else {
		state.pending.discard()
		state.pending = nil
	}
	u("DestroyWindow", d.hwnd)
}

func (d *desktop) showUpdateToast() {
	if d.updates.pending == nil {
		return
	}
	d.updates.toast = true
	if d.hwnd != 0 {
		u("SetTimer", d.hwnd, updateToastTimer, updateToastDuration, 0)
	}
	d.invalidate()
}

func (d *desktop) hideUpdateToast() {
	d.updates.toast = false
	if d.hwnd != 0 {
		u("KillTimer", d.hwnd, updateToastTimer)
	}
	d.invalidate()
}

func (d *desktop) drawUpdateToast() {
	if !d.updates.toast || d.updates.pending == nil {
		return
	}
	w := min(376, d.W-32)
	card := box{d.W - w - 16, d.H - 146, w, 130}
	d.shape(card, 12, d.p.card, d.p.green)
	d.hit(card, "", nil)
	d.glyph(box{card.x + 12, card.y + 10, 28, 32}, icoCheck, 20, d.p.green)
	d.write(box{card.x + 46, card.y + 8, card.w - 90, 34}, "Обновление скачано", 16, 700, d.p.ink, alignL)
	d.iconButton(box{card.right() - 40, card.y + 8, 32, 32}, icoClose, updateDismissTip, false, d.hideUpdateToast)
	d.write(box{card.x + 16, card.y + 44, card.w - 32, 26}, "Версия "+d.updates.pending.Version+" готова к установке.", 13, 400, d.p.muted, alignL)
	d.button(box{card.right() - 200, card.bottom() - 48, 184, 36}, icoReset, "Перезапустить", true, updateRestartTip, func() { d.closeWithUpdate(true) })
}

func startInstaller(exe string, stage *stagedUpdate, restart bool) error {
	helper := filepath.Join(stage.dir, "updater.exe")
	if err := copyUpdateFile(exe, helper); err != nil {
		return err
	}
	cmd := exec.Command(helper, "--apply-update", strconv.Itoa(os.Getpid()), filepath.Base(exe), strconv.FormatBool(restart))
	cmd.Dir = filepath.Dir(exe)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if err := cmd.Start(); err != nil {
		_ = os.Remove(helper)
		return err
	}
	_ = cmd.Process.Release()
	return nil
}

func copyUpdateFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Sync()
	}
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(dst)
	}
	return err
}

func waitProcess(pid int, timeout uint32) error {
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err == windows.ERROR_INVALID_PARAMETER {
		return nil // The process has already exited.
	}
	if err != nil {
		return err
	}
	defer windows.CloseHandle(handle)
	status, err := windows.WaitForSingleObject(handle, timeout)
	if err != nil {
		return err
	}
	if status != windows.WAIT_OBJECT_0 {
		return errors.New("предыдущий процесс не завершился")
	}
	return nil
}

func installerArgs(args []string) (int, string, bool, error) {
	if len(args) != 4 || args[0] != "--apply-update" || !safeFileName(args[2]) || !strings.EqualFold(filepath.Ext(args[2]), ".exe") {
		return 0, "", false, errors.New("некорректные параметры обновления")
	}
	pid, err := strconv.Atoi(args[1])
	if err != nil || pid <= 0 || pid == os.Getpid() {
		return 0, "", false, errors.New("некорректный процесс обновления")
	}
	restart, err := strconv.ParseBool(args[3])
	return pid, args[2], restart, err
}

func verifyStagedFile(path string, info updateInfo) error {
	if !newerVersion(info.Version, appVersion) || !validDigest(info.Digest) || info.Size <= 0 || info.Size > maxUpdateSize {
		return errors.New("некорректные данные обновления")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(f, info.Size+1))
	f.Close()
	if err != nil {
		return err
	}
	if n != info.Size || !strings.EqualFold("sha256:"+hex.EncodeToString(hash.Sum(nil)), info.Digest) {
		return errors.New("файл обновления повреждён")
	}
	return verifyExecutable(path)
}

func writeUpdateMarker(exe string, marker installedUpdate) error {
	data, err := json.Marshal(marker)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(exe), "update-notes-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), updateMarker(exe))
}

func launchUpdatedApplication(path string) error {
	cmd := exec.Command(path)
	cmd.Dir = filepath.Dir(path)
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return nil
}

func applyDownloadedUpdate(args []string) (err error) {
	pid, targetName, restart, err := installerArgs(args)
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	dir := filepath.Dir(self)
	if filepath.Base(self) != "updater.exe" || !strings.HasPrefix(filepath.Base(dir), updateDirectoryPrefix) {
		return errors.New("неверное расположение установщика")
	}
	target := filepath.Join(filepath.Dir(dir), targetName)
	marker := installedUpdate{Directory: filepath.Base(dir), HelperPID: os.Getpid()}
	defer func() {
		if err != nil {
			marker.Error = err.Error()
			_ = writeUpdateMarker(target, marker)
		}
	}()
	if err = waitProcess(pid, 60_000); err != nil {
		return err
	}
	meta, err := os.ReadFile(filepath.Join(dir, "update.json"))
	if err != nil {
		return err
	}
	if err = json.Unmarshal(meta, &marker.updateInfo); err != nil {
		return err
	}
	next := filepath.Join(dir, "application.exe")
	if err = verifyStagedFile(next, marker.updateInfo); err != nil {
		return err
	}
	backup := filepath.Join(dir, "previous.exe")
	if err = copyUpdateFile(target, backup); err != nil {
		return err
	}
	if err = writeUpdateMarker(target, marker); err != nil {
		return err
	}
	// Both files are on the same volume. Rename replaces the old EXE in one
	// operation, after the old application process has exited.
	if err = os.Rename(next, target); err != nil {
		return err
	}
	if restart {
		if err = launchUpdatedApplication(target); err != nil {
			if rollbackErr := os.Rename(backup, target); rollbackErr != nil {
				return fmt.Errorf("запуск: %w; резервная копия: %s (%v)", err, backup, rollbackErr)
			}
			return err
		}
	}
	return nil
}

func readInstalledUpdate(exe string) (*installedUpdate, error) {
	data, err := os.ReadFile(updateMarker(exe))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var marker installedUpdate
	if err := json.Unmarshal(data, &marker); err != nil {
		return nil, err
	}
	if !safeFileName(marker.Directory) || !strings.HasPrefix(marker.Directory, updateDirectoryPrefix) || marker.HelperPID <= 0 {
		return nil, errors.New("некорректный файл состояния обновления")
	}
	// The helper may still be exiting after it starts the new executable.
	if err := waitProcess(marker.HelperPID, 3000); err == nil {
		dir := filepath.Join(filepath.Dir(exe), marker.Directory)
		if info, e := os.Lstat(dir); e == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
			_ = os.RemoveAll(dir)
		}
	}
	return &marker, nil
}

func (d *desktop) openInstalledUpdate() {
	marker, err := readInstalledUpdate(d.updates.exe)
	if err != nil {
		d.updates.status = "Не удалось прочитать состояние обновления."
		return
	}
	if marker == nil {
		return
	}
	if marker.Error != "" {
		d.updates.status = "Не удалось установить обновление."
		_ = os.Remove(updateMarker(d.updates.exe))
		return
	}
	if marker.Version == appVersion {
		d.updates.page = &marker.updateInfo
		d.updates.installed = true
	} else {
		d.updates.status = "Установка обновления не завершилась."
		_ = os.Remove(updateMarker(d.updates.exe))
	}
}

func (d *desktop) drawUpdatePage() {
	state := &d.updates
	page := state.page
	w := min(760, d.W-48)
	h := min(680, d.H-48)
	card := box{(d.W - w) / 2, (d.H - h) / 2, w, h}
	d.card(card)
	x, y := card.x+26, card.y+24
	title := "Доступно обновление"
	subtitle := "Версия " + page.Version + " готова к установке."
	if state.installed {
		title = "Что нового"
		subtitle = "Установлена версия " + page.Version + "."
	}
	d.glyph(box{x, y, 42, 42}, icoCheck, 27, d.p.green)
	d.write(box{x + 52, y, w - 104, 42}, title, 26, 700, d.p.ink, alignL)
	y += 50
	d.write(box{x, y, w - 52, 30}, subtitle, 15, 500, d.p.muted, alignL)
	y += 46
	d.line(x, y, w-52)
	y += 14
	area := box{x, y, w - 44, max(40, card.bottom()-86-y)}
	end := d.crop(area)
	pos := area.y - state.offset
	for _, line := range strings.Split(releaseNotes(page.Notes), "\n") {
		pos += max(16, d.wrap(area.x, pos, area.w-18, line, 16, d.p.ink)) + 6
	}
	end()
	d.scroll(area, &state.offset, pos-area.y+state.offset+12, 72)
	buttonY := card.bottom() - 62
	if state.installed {
		d.button(box{card.right() - 190, buttonY, 164, 40}, icoCheck, "Продолжить", true, "", d.dismissUpdatePage)
	} else {
		d.button(box{card.right() - 340, buttonY, 126, 40}, "", "Позже", false, "", d.dismissUpdatePage)
		d.button(box{card.right() - 202, buttonY, 176, 40}, icoReset, "Перезапустить", true, "", func() { d.closeWithUpdate(true) })
	}
}

func showInstallerError(err error) {
	user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(wide("Не удалось установить обновление.\n"+err.Error()))), uintptr(unsafe.Pointer(wide("Eco Calculator"))), 0x10)
}
