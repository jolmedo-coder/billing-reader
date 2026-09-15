# Windows Line Ending Fix

## Problem

TransferMatcher was not finding any matches on Windows, even though the app ran successfully and processed files. The Transaction IDs from the "Estado de Cuenta" were not being extracted, resulting in zero matches.

## Root Cause

The issue was caused by **line ending differences** between Windows and Linux:

### Windows Text Files
- Use `\r\n` (Carriage Return + Line Feed) for line endings
- Both `pdftotext` and Tesseract OCR output text with `\r\n` on Windows

### Linux Text Files
- Use `\n` (Line Feed only) for line endings

### The Regex Problem

The critical regex in `internal/statement/statement.go` (line 36) that extracts Transaction IDs and amounts from "Estado de Cuenta" files is:

```go
reCodeAmountLine = regexp.MustCompile(`(?m)^[ \t]*([A-Z0-9]{6,20})[ \t]+.*?\$[ \t]*([\d.,]+)[ \t]*$`)
```

The pattern ends with `[ \t]*$`:
- `[ \t]*` matches zero or more spaces or tabs
- `$` matches "end of line" (before `\n`)

**On Windows**, text lines end with `\r\n`:
```
MM604W2KUM987                                    $ 39.000,00\r\n
```

The `\r` character is **NOT** a space or tab, so the regex fails to match because it expects only spaces/tabs before the end of line.

### Impact

- **Statement parsing**: No Transaction IDs extracted from "Estado de Cuenta" → no reference codes to match against
- **Result**: Zero matches, even when transfers exist in both files

## Solution

Normalize line endings to `\n` immediately after reading text from:
1. `pdftotext` output (in `internal/statement/statement.go`)
2. Tesseract OCR output (in `internal/ocr/ocr.go`)

### Changes Made

#### 1. `internal/statement/statement.go`
In the `runPdftotext` function, after reading text:

```go
// Windows path (reading from temp file)
text := strings.ReplaceAll(string(data), "\r\n", "\n")
return text, nil

// Linux path (reading from stdout)
text := strings.ReplaceAll(string(out), "\r\n", "\n")
return text, nil
```

#### 2. `internal/ocr/ocr.go`
In the `ImageToText` function, after getting OCR text:

```go
// Normalize line endings: Tesseract on Windows may output \r\n.
text = strings.ReplaceAll(text, "\r\n", "\n")
return text, nil
```

## Benefits

- ✅ **Cross-platform compatibility**: Same behavior on Windows and Linux
- ✅ **No regex changes needed**: All existing patterns work without modification
- ✅ **Minimal performance impact**: `strings.ReplaceAll` is fast
- ✅ **Defensive coding**: Even if input already has `\n`, the replacement is harmless

## Testing

After this fix:
- All existing tests pass
- Transaction IDs are correctly extracted on Windows
- Matching works as expected on both platforms

## Related Files

- `internal/statement/statement.go` - Normalizes `pdftotext` output
- `internal/ocr/ocr.go` - Normalizes Tesseract OCR output
- `internal/patterns/patterns.go` - Uses the normalized text for pattern matching
- `internal/match/match.go` - Compares normalized transaction IDs

## Prevention

This fix prevents the common cross-platform issue where text processing code works on the development platform (Linux) but fails on Windows due to line ending differences. Always normalize line endings when processing text from external tools that may behave differently across platforms.
