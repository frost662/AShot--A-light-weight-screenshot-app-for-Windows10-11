//go:build windows

package main

// Text recognition uses the OCR engine built into Windows 10 and 11
// (Windows.Media.Ocr). It is run through Windows PowerShell, so AShot needs no
// extra files. It uses the OCR languages installed for the Windows account.

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

// ocrScript reads the PNG named by ASHOT_OCR_PATH and writes its text to stdout.
// The generic-task lookup uses [char]96 (a backtick) because Go raw strings cannot hold one.
const ocrScript = `$ErrorActionPreference = 'Stop'
try {
  [Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false
  Add-Type -AssemblyName System.Runtime.WindowsRuntime
  [Windows.Storage.StorageFile,Windows.Storage,ContentType=WindowsRuntime] | Out-Null
  [Windows.Storage.Streams.IRandomAccessStream,Windows.Storage.Streams,ContentType=WindowsRuntime] | Out-Null
  [Windows.Graphics.Imaging.BitmapDecoder,Windows.Foundation,ContentType=WindowsRuntime] | Out-Null
  [Windows.Graphics.Imaging.SoftwareBitmap,Windows.Foundation,ContentType=WindowsRuntime] | Out-Null
  [Windows.Media.Ocr.OcrEngine,Windows.Foundation,ContentType=WindowsRuntime] | Out-Null
  $asTask = [System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
    $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and
    $_.GetParameters()[0].ParameterType.Name -eq ('IAsyncOperation' + [char]96 + '1')
  } | Select-Object -First 1
  function Await($op, $type) {
    $task = $asTask.MakeGenericMethod($type).Invoke($null, @($op))
    $task.Wait(-1) | Out-Null
    return $task.Result
  }
  $file = Await ([Windows.Storage.StorageFile]::GetFileFromPathAsync($env:ASHOT_OCR_PATH)) ([Windows.Storage.StorageFile])
  $stream = Await ($file.OpenAsync([Windows.Storage.FileAccessMode]::Read)) ([Windows.Storage.Streams.IRandomAccessStream])
  $decoder = Await ([Windows.Graphics.Imaging.BitmapDecoder]::CreateAsync($stream)) ([Windows.Graphics.Imaging.BitmapDecoder])
  $bitmap = Await ($decoder.GetSoftwareBitmapAsync()) ([Windows.Graphics.Imaging.SoftwareBitmap])
  if ($bitmap.BitmapPixelFormat -ne [Windows.Graphics.Imaging.BitmapPixelFormat]::Bgra8) {
    $bitmap = [Windows.Graphics.Imaging.SoftwareBitmap]::Convert($bitmap, [Windows.Graphics.Imaging.BitmapPixelFormat]::Bgra8)
  }
  $engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromUserProfileLanguages()
  if ($engine -eq $null) { throw 'Windows has no OCR language installed. Add one in Windows language settings.' }
  $max = [Windows.Media.Ocr.OcrEngine]::MaxImageDimension
  if ($bitmap.PixelWidth -gt $max -or $bitmap.PixelHeight -gt $max) {
    throw ('The selected area is too large to read text from (limit ' + $max + ' px per side). Select a smaller area.')
  }
  $result = Await ($engine.RecognizeAsync($bitmap)) ([Windows.Media.Ocr.OcrResult])
  $lines = @()
  foreach ($line in $result.Lines) { $lines += $line.Text }
  [Console]::Out.Write(($lines -join [Environment]::NewLine))
} catch {
  [Console]::Error.Write($_.Exception.Message)
  exit 1
}
`

// ocrText and ocrErr hold the last result. The worker sets them, then posts
// wmOCRDone, and the UI thread reads them in finishOCR.
var (
	ocrText string
	ocrErr  error
)

// startOCR reads the text in img on a background thread.
func startOCR(img *image.RGBA) {
	go func() {
		text, err := recognizeText(img)
		ocrText, ocrErr = text, err
		call(pPostMessage, mainWnd, wmOCRDone, 0, 0)
	}()
}

// recognizeText returns the text in img, one line per row of text.
func recognizeText(img *image.RGBA) (string, error) {
	path := filepath.Join(os.TempDir(), "AShot-ocr-"+strconv.FormatInt(time.Now().UnixNano(), 36)+".png")
	if err := writePNG(path, img); err != nil {
		return "", err
	}
	defer os.Remove(path)

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell.exe",
		"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-EncodedCommand", encodePowerShell(ocrScript))
	cmd.Env = append(os.Environ(), "ASHOT_OCR_PATH="+path)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return "", errors.New("Reading the text took too long.")
	}
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = "Text recognition is not available on this PC."
		}
		return "", errors.New(msg)
	}
	return strings.TrimSpace(strings.TrimPrefix(string(out), "\uFEFF")), nil
}

// encodePowerShell turns a script into the base64 UTF-16LE form that
// powershell -EncodedCommand expects.
func encodePowerShell(s string) string {
	u := utf16.Encode([]rune(s))
	b := make([]byte, 0, len(u)*2)
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	return base64.StdEncoding.EncodeToString(b)
}

// finishOCR runs on the UI thread: it copies the text and tells the user.
func finishOCR() {
	if ocrErr != nil {
		balloon("Text was not copied", ocrErr.Error())
		return
	}
	text := strings.TrimSpace(ocrText)
	if text == "" {
		balloon("No text found", "There is no readable text in the screenshot.")
		return
	}
	if !copyText(mainWnd, text) {
		balloon("Text was not copied", "The clipboard is in use by another program. Try again.")
		return
	}
	balloon("Text copied", preview(text))
}

// preview returns the first line of text, shortened for a notification.
func preview(text string) string {
	line := text
	if i := strings.IndexAny(line, "\r\n"); i >= 0 {
		line = line[:i]
	}
	r := []rune(strings.TrimSpace(line))
	if len(r) > 90 {
		return string(r[:90]) + "..."
	}
	return string(r)
}

// copyText puts text on the clipboard as CF_UNICODETEXT.
func copyText(owner uintptr, text string) bool {
	u := syscall.StringToUTF16(text)
	hMem := call(pGlobalAlloc, 0x2 /* GMEM_MOVEABLE */, uintptr(len(u)*2))
	if hMem == 0 {
		return false
	}
	p := call(pGlobalLock, hMem)
	if p == 0 {
		call(pGlobalFree, hMem)
		return false
	}
	copy(unsafe.Slice((*uint16)(toPtr(p)), len(u)), u)
	call(pGlobalUnlock, hMem)

	opened := false
	for i := 0; i < 10 && !opened; i++ {
		opened = call(pOpenClipboard, owner) != 0
		if !opened {
			time.Sleep(25 * time.Millisecond)
		}
	}
	if !opened {
		call(pGlobalFree, hMem)
		return false
	}
	call(pEmptyClipboard)
	ok := call(pSetClipboardData, cfUnicodeText, hMem) != 0
	call(pCloseClipboard)
	if !ok {
		call(pGlobalFree, hMem)
	}
	return ok
}
