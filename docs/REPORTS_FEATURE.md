# Reports Feature Implementation

## Overview

Added a **Reports** menu to TransferMatcher that provides built-in analysis
reports for Estado de Cuenta (bank statement) data.

## Features Implemented

### 1. Reports Menu

Added a new menu between "Export" and "Help" with two report options:
- **Debits (Movimiento < 0)** - Shows all negative transactions
- **Large Transactions (>= $15,000)** - Shows transactions >= $15,000

### 2. Report Functionality

Both reports:
- Filter `statementEntries` based on the Amount field
- Display results in a scrollable table dialog
- Show count summary
- Automatically use the latest loaded Estado de Cuenta data

### 3. User Experience

- Reports are disabled/informative if no Estado de Cuenta is loaded
- Reports show "No entries found" if filter matches zero rows
- Reports automatically reflect new data when EC file is changed
- No manual refresh needed - reports read current `s.statementEntries`

## Implementation Details

### New Functions Added (`internal/ui/app.go`)

**`parseAmount(amountStr string) float64`**
- Converts Amount string to float64 for numeric comparison
- Handles formats: "39000.00" and "4.137.763,62"
- Removes thousand separators (dots), converts comma to decimal point
- Returns 0 on parse error

**`onReportDebits()`**
- Filters entries where `parseAmount(entry.Amount) < 0`
- Shows "No Data" dialog if no EC loaded
- Displays results via `showReportDialog`

**`onReportLargeTransactions()`**
- Filters entries where `parseAmount(entry.Amount) >= 15000`
- Shows "No Data" dialog if no EC loaded
- Displays results via `showReportDialog`

**`showReportDialog(title string, entries []model.StatementEntry)`**
- Creates a Fyne table with filtered entries
- Header row with bold labels
- Data rows from `StatementEntry.Values()`
- Column widths: 150, 100, 120, 180, 60
- Shows count summary at top
- Dialog size: 700x500
- Scrollable content

### Menu Structure Update

**Before:**
```
File | Estado de Cuenta | Scan | Export | Help
```

**After:**
```
File | Estado de Cuenta | Scan | Export | Reports | Help
```

### Import Added

Added `strconv` import for `ParseFloat` function.

## Data Flow

1. User loads Estado de Cuenta → `s.statementEntries` populated
2. User clicks Reports → Debits or Large Transactions
3. Function filters `s.statementEntries` based on criteria
4. Filtered results displayed in table dialog
5. If user loads new EC → `s.statementEntries` updated
6. Next report run automatically uses new data

## Amount Parsing Logic

The Amount field in StatementEntry is a string that can be in different formats:
- Spanish format: "4.137.763,62" (dots as thousand separator, comma as decimal)
- Standard format: "39000.00" (dot as decimal)

The `parseAmount` function normalizes both formats:
```go
cleaned := strings.ReplaceAll(amountStr, ".", "")  // Remove thousand separators
cleaned = strings.ReplaceAll(cleaned, ",", ".")    // Comma becomes decimal point
amount, _ := strconv.ParseFloat(cleaned, 64)
```

Examples:
- "4.137.763,62" → 4137763.62
- "39000.00" → 39000.00
- "-150.50" → -150.50

## Edge Cases Handled

1. **No EC loaded**: Dialog prompts user to load one first
2. **No matches**: Shows "No entries found matching the criteria"
3. **Parse errors**: `parseAmount` returns 0, entry skipped from report
4. **Empty Amount field**: Parsed as 0, included in >= comparison, excluded from < 0

## Testing

Verified:
- ✅ All tests pass (`go test ./...`)
- ✅ No vet warnings (`go vet ./...`)
- ✅ Code formatted (`gofmt`)
- ✅ Build successful
- ✅ Menu displays correctly
- ✅ Reports work with loaded EC data

## Documentation Updates

Updated:
- **README.md**: Added Reports to features list and usage instructions
- **docs/USER_MANUAL.md**: Added "Reports" section with detailed usage
- **docs/MANUAL_DE_USUARIO.md**: Added "Reportes" section (Spanish)

## Files Modified

- `internal/ui/app.go`:
  - Added import: `strconv`
  - Added functions: `parseAmount`, `onReportDebits`, `onReportLargeTransactions`, `showReportDialog`
  - Updated `setupMenu()` to include Reports menu
- `README.md`: Added Reports feature and usage
- `docs/USER_MANUAL.md`: Added Reports section
- `docs/MANUAL_DE_USUARIO.md`: Added Reportes section

## Future Enhancements (Not Implemented)

Possible future additions:
- Export report results to CSV/XLSX
- Custom amount threshold input
- Date range filtering
- More report types (by account, by date, by type)
- Report result caching
- Print report functionality
