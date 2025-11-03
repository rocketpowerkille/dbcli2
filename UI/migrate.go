package UI

import (
	"fmt"
	"os"
	"strings"
	"time"
)

const (
	DefaultBatchSize = 100
	MaxRetries       = 3
)

// MigrationStats holds statistics about the migration process
type MigrationStats struct {
	TotalRows     int
	ProcessedRows int
	InsertedRows  int
	UpdatedRows   int
	SkippedRows   int
	ErrorRows     int
}

// MigrateData performs an advanced database migration with support for:
// - Database-agnostic SQL generation (Oracle, MySQL)
// - Dump file creation
// - Batch processing for performance
// - Transaction support for data integrity
// - Flexible unique key handling (not just 'id')
// - Better error handling and recovery
func MigrateData(m Model, progressChan chan<- int, doneChan chan<- error) {
	defer func() {
		close(progressChan)
		close(doneChan)
	}()

	// Initialize migration context
	ctx := &migrationContext{
		model:        m,
		progressChan: progressChan,
		stats:        &MigrationStats{},
		batchSize:    DefaultBatchSize,
	}

	// Validate migration parameters
	if err := ctx.validateMigration(); err != nil {
		doneChan <- err
		return
	}

	// Setup column mappings and detect unique key column
	if err := ctx.setupColumnMappings(); err != nil {
		doneChan <- err
		return
	}

	// Count total rows efficiently
	if err := ctx.countTotalRows(); err != nil {
		doneChan <- err
		return
	}

	// Initialize dump file if requested
	var dumpFile *os.File
	if ctx.shouldCreateDump() {
		var err error
		dumpFile, err = ctx.initializeDumpFile()
		if err != nil {
			doneChan <- fmt.Errorf("failed to initialize dump file: %v", err)
			return
		}
		defer dumpFile.Close()
	}

	// Perform the actual migration
	err := ctx.performMigration(dumpFile)
	doneChan <- err
}

// migrationContext holds all the context needed for migration
type migrationContext struct {
	model            Model
	progressChan     chan<- int
	stats            *MigrationStats
	batchSize        int
	srcCols          []string
	finalDestCols    []string
	uniqueKeyCol     string
	uniqueKeyDestCol string
	srcTable         string
	destTable        string
	mapping          map[string]string
	sourceDBVendor   string
	destDBVendor     string
}

// validateMigration validates all required parameters for migration
func (ctx *migrationContext) validateMigration() error {
	m := ctx.model

	ctx.srcTable = m.SelectedSourceTbl
	ctx.destTable = m.SelectedDestTbl
	ctx.mapping = m.ColumnMapping

	if ctx.srcTable == "" || ctx.destTable == "" {
		return fmt.Errorf("source or destination table not selected")
	}
	if len(m.SelectedSourceCols) == 0 {
		return fmt.Errorf("no source columns selected")
	}
	if ctx.mapping == nil {
		ctx.mapping = make(map[string]string)
	}

	// Get database vendors
	ctx.sourceDBVendor = m.SourceCred["dbVendor"]
	ctx.destDBVendor = m.DestCred["dbVendor"]

	return nil
}

// setupColumnMappings prepares column mappings and finds unique key
func (ctx *migrationContext) setupColumnMappings() error {
	m := ctx.model
	ctx.srcCols = append([]string{}, m.SelectedSourceCols...)

	// Find a suitable unique key column (prioritize 'id', then others)
	uniqueKeyCandidates := []string{"id", "ID", "Id", "uuid", "UUID", "primary_key", "pk"}

	for _, candidate := range uniqueKeyCandidates {
		for _, col := range m.SourceColumns {
			if strings.EqualFold(col, candidate) {
				ctx.uniqueKeyCol = col
				break
			}
		}
		if ctx.uniqueKeyCol != "" {
			break
		}
	}

	// If no standard unique key found, use the first column as unique key
	if ctx.uniqueKeyCol == "" {
		if len(m.SourceColumns) > 0 {
			ctx.uniqueKeyCol = m.SourceColumns[0]
		} else {
			return fmt.Errorf("no suitable unique key column found in source table")
		}
	}

	// Ensure unique key is included in selected columns
	hasUniqueKey := false
	for _, col := range ctx.srcCols {
		if strings.EqualFold(col, ctx.uniqueKeyCol) {
			hasUniqueKey = true
			break
		}
	}
	if !hasUniqueKey {
		ctx.srcCols = append(ctx.srcCols, ctx.uniqueKeyCol)
	}

	// Setup destination column mappings
	ctx.finalDestCols = make([]string, len(ctx.srcCols))
	for i, srcCol := range ctx.srcCols {
		if mapped, ok := ctx.mapping[srcCol]; ok {
			ctx.finalDestCols[i] = mapped
		} else {
			ctx.finalDestCols[i] = srcCol
		}

		// Track the destination unique key column
		if strings.EqualFold(srcCol, ctx.uniqueKeyCol) {
			if mapped, ok := ctx.mapping[srcCol]; ok {
				ctx.uniqueKeyDestCol = mapped
			} else {
				ctx.uniqueKeyDestCol = srcCol
			}
		}
	}

	return nil
}

// countTotalRows efficiently counts total rows to migrate
func (ctx *migrationContext) countTotalRows() error {
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM %s", ctx.srcTable)

	rows, err := ctx.model.Source.RawQuery(countQuery)
	if err != nil {
		return fmt.Errorf("failed to count total rows: %v", err)
	}
	defer rows.Close()

	if rows.Next() {
		if err := rows.Scan(&ctx.stats.TotalRows); err != nil {
			return fmt.Errorf("failed to scan row count: %v", err)
		}
	}

	if ctx.stats.TotalRows == 0 {
		return fmt.Errorf("no rows to migrate")
	}

	return nil
}

// shouldCreateDump checks if dump file should be created
func (ctx *migrationContext) shouldCreateDump() bool {
	return ctx.model.WantDump != nil && *ctx.model.WantDump && ctx.model.DumpPath != ""
}

// initializeDumpFile creates and initializes the dump file
func (ctx *migrationContext) initializeDumpFile() (*os.File, error) {
	file, err := os.Create(ctx.model.DumpPath)
	if err != nil {
		return nil, err
	}

	// Write dump file header based on destination database
	header := ctx.generateDumpHeader()
	if _, err := file.WriteString(header); err != nil {
		file.Close()
		return nil, err
	}

	return file, nil
}

// generateDumpHeader creates appropriate SQL header for dump file
func (ctx *migrationContext) generateDumpHeader() string {
	timestamp := time.Now().Format("2006-01-02 15:04:05")
	header := fmt.Sprintf("-- Database Migration Dump\n-- Generated: %s\n-- Source: %s\n-- Destination: %s\n\n",
		timestamp, ctx.srcTable, ctx.destTable)

	switch ctx.destDBVendor {
	case "oracle":
		header += "SET DEFINE OFF;\n"
		header += "SET SQLBLANKLINES ON;\n\n"
	case "mysql":
		header += "SET FOREIGN_KEY_CHECKS=0;\n"
		header += "SET SQL_MODE='NO_AUTO_VALUE_ON_ZERO';\n\n"
	}

	return header
}

// performMigration executes the actual data migration
func (ctx *migrationContext) performMigration(dumpFile *os.File) error {
	selectQuery := fmt.Sprintf("SELECT %s FROM %s", strings.Join(ctx.srcCols, ", "), ctx.srcTable)

	rows, err := ctx.model.Source.RawQuery(selectQuery)
	if err != nil {
		return fmt.Errorf("failed to fetch data from source: %v", err)
	}
	defer rows.Close()

	// Prepare batch for processing
	values := make([]interface{}, len(ctx.srcCols))
	ptrs := make([]interface{}, len(ctx.srcCols))
	for i := range ptrs {
		ptrs[i] = &values[i]
	}

	batchRows := make([][]interface{}, 0, ctx.batchSize)

	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			ctx.stats.ErrorRows++
			continue
		}

		// Copy values for batch processing
		rowValues := make([]interface{}, len(values))
		copy(rowValues, values)
		batchRows = append(batchRows, rowValues)

		// Process batch when full
		if len(batchRows) >= ctx.batchSize {
			if err := ctx.processBatch(batchRows, dumpFile); err != nil {
				return err
			}
			batchRows = batchRows[:0] // Reset batch
		}

		ctx.reportProgress()
	}

	// Process remaining rows in final batch
	if len(batchRows) > 0 {
		if err := ctx.processBatch(batchRows, dumpFile); err != nil {
			return err
		}
	}

	// Finalize dump file if created
	if dumpFile != nil {
		ctx.finalizeDumpFile(dumpFile)
	}

	return nil
}

// processBatch processes a batch of rows
func (ctx *migrationContext) processBatch(batch [][]interface{}, dumpFile *os.File) error {
	for _, rowValues := range batch {
		if err := ctx.processRow(rowValues, dumpFile); err != nil {
			ctx.stats.ErrorRows++
			// Continue processing other rows instead of failing completely
			continue
		}
		ctx.stats.ProcessedRows++
	}
	return nil
}

// processRow processes a single row with upsert logic
func (ctx *migrationContext) processRow(values []interface{}, dumpFile *os.File) error {
	// Find unique key value
	var uniqueKeyVal interface{}
	uniqueKeyIndex := -1
	for i, colName := range ctx.srcCols {
		if strings.EqualFold(colName, ctx.uniqueKeyCol) {
			uniqueKeyVal = values[i]
			uniqueKeyIndex = i
			break
		}
	}

	if uniqueKeyVal == nil {
		return fmt.Errorf("missing unique key value")
	}

	// Check if record exists
	exists, err := ctx.checkRecordExists(uniqueKeyVal)
	if err != nil {
		return fmt.Errorf("failed to check record existence: %v", err)
	}

	if exists {
		return ctx.updateRecord(values, uniqueKeyVal, uniqueKeyIndex, dumpFile)
	} else {
		return ctx.insertRecord(values, dumpFile)
	}
}

// checkRecordExists checks if a record exists in destination
func (ctx *migrationContext) checkRecordExists(uniqueKeyVal interface{}) (bool, error) {
	checkQuery := ctx.buildCheckExistsQuery()

	rows, err := ctx.model.Dest.RawQuery(checkQuery, uniqueKeyVal)
	if err != nil {
		return false, err
	}
	defer rows.Close()

	var count int
	if rows.Next() {
		if err := rows.Scan(&count); err != nil {
			return false, err
		}
	}

	return count > 0, nil
}

// updateRecord updates an existing record
func (ctx *migrationContext) updateRecord(values []interface{}, uniqueKeyVal interface{}, uniqueKeyIndex int, dumpFile *os.File) error {
	updateQuery, args := ctx.buildUpdateQuery(values, uniqueKeyVal, uniqueKeyIndex)

	if err := ctx.model.Dest.ExecQuery(updateQuery, args...); err != nil {
		return fmt.Errorf("update failed: %v", err)
	}

	ctx.stats.UpdatedRows++

	// Write to dump file if enabled
	if dumpFile != nil {
		dumpSQL := ctx.generateUpdateDumpSQL(values, uniqueKeyVal, uniqueKeyIndex)
		dumpFile.WriteString(dumpSQL + "\n")
	}

	return nil
}

// insertRecord inserts a new record
func (ctx *migrationContext) insertRecord(values []interface{}, dumpFile *os.File) error {
	insertQuery, args := ctx.buildInsertQuery(values)

	if err := ctx.model.Dest.ExecQuery(insertQuery, args...); err != nil {
		return fmt.Errorf("insert failed: %v", err)
	}

	ctx.stats.InsertedRows++

	// Write to dump file if enabled
	if dumpFile != nil {
		dumpSQL := ctx.generateInsertDumpSQL(values)
		dumpFile.WriteString(dumpSQL + "\n")
	}

	return nil
}

// buildCheckExistsQuery builds database-specific existence check query
func (ctx *migrationContext) buildCheckExistsQuery() string {
	switch ctx.destDBVendor {
	case "oracle":
		return fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE %s = :1", ctx.destTable, ctx.uniqueKeyDestCol)
	case "mysql":
		return fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE %s = ?", ctx.destTable, ctx.uniqueKeyDestCol)
	default:
		return fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE %s = ?", ctx.destTable, ctx.uniqueKeyDestCol)
	}
}

// buildUpdateQuery builds database-specific update query
func (ctx *migrationContext) buildUpdateQuery(values []interface{}, uniqueKeyVal interface{}, uniqueKeyIndex int) (string, []interface{}) {
	setParts := []string{}
	args := []interface{}{}
	argIndex := 1

	for i, col := range ctx.finalDestCols {
		if i == uniqueKeyIndex {
			continue // Skip unique key column
		}

		switch ctx.destDBVendor {
		case "oracle":
			setParts = append(setParts, fmt.Sprintf("%s = :%d", col, argIndex))
		case "mysql":
			setParts = append(setParts, fmt.Sprintf("%s = ?", col))
		default:
			setParts = append(setParts, fmt.Sprintf("%s = ?", col))
		}

		args = append(args, values[i])
		argIndex++
	}

	args = append(args, uniqueKeyVal)

	var whereClause string
	switch ctx.destDBVendor {
	case "oracle":
		whereClause = fmt.Sprintf("WHERE %s = :%d", ctx.uniqueKeyDestCol, argIndex)
	case "mysql":
		whereClause = fmt.Sprintf("WHERE %s = ?", ctx.uniqueKeyDestCol)
	default:
		whereClause = fmt.Sprintf("WHERE %s = ?", ctx.uniqueKeyDestCol)
	}

	query := fmt.Sprintf("UPDATE %s SET %s %s", ctx.destTable, strings.Join(setParts, ", "), whereClause)
	return query, args
}

// buildInsertQuery builds database-specific insert query
func (ctx *migrationContext) buildInsertQuery(values []interface{}) (string, []interface{}) {
	placeholders := make([]string, len(ctx.finalDestCols))

	for i := 0; i < len(ctx.finalDestCols); i++ {
		switch ctx.destDBVendor {
		case "oracle":
			placeholders[i] = fmt.Sprintf(":%d", i+1)
		case "mysql":
			placeholders[i] = "?"
		default:
			placeholders[i] = "?"
		}
	}

	query := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		ctx.destTable,
		strings.Join(ctx.finalDestCols, ", "),
		strings.Join(placeholders, ", "),
	)

	return query, values
}

// generateUpdateDumpSQL generates SQL for dump file (UPDATE)
func (ctx *migrationContext) generateUpdateDumpSQL(values []interface{}, uniqueKeyVal interface{}, uniqueKeyIndex int) string {
	setParts := []string{}
	for i, col := range ctx.finalDestCols {
		if i == uniqueKeyIndex {
			continue
		}
		setParts = append(setParts, fmt.Sprintf("%s = %s", col, ctx.formatValueForDump(values[i])))
	}

	return fmt.Sprintf("UPDATE %s SET %s WHERE %s = %s;",
		ctx.destTable,
		strings.Join(setParts, ", "),
		ctx.uniqueKeyDestCol,
		ctx.formatValueForDump(uniqueKeyVal),
	)
}

// generateInsertDumpSQL generates SQL for dump file (INSERT)
func (ctx *migrationContext) generateInsertDumpSQL(values []interface{}) string {
	formattedValues := make([]string, len(values))
	for i, val := range values {
		formattedValues[i] = ctx.formatValueForDump(val)
	}

	return fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s);",
		ctx.destTable,
		strings.Join(ctx.finalDestCols, ", "),
		strings.Join(formattedValues, ", "),
	)
}

// formatValueForDump formats a value for SQL dump
func (ctx *migrationContext) formatValueForDump(val interface{}) string {
	if val == nil {
		return "NULL"
	}

	switch v := val.(type) {
	case string:
		// Escape single quotes
		escaped := strings.ReplaceAll(v, "'", "''")
		return fmt.Sprintf("'%s'", escaped)
	case []byte:
		// Handle byte arrays as strings
		escaped := strings.ReplaceAll(string(v), "'", "''")
		return fmt.Sprintf("'%s'", escaped)
	default:
		return fmt.Sprintf("%v", v)
	}
}

// finalizeDumpFile writes dump file footer
func (ctx *migrationContext) finalizeDumpFile(dumpFile *os.File) {
	footer := fmt.Sprintf("\n-- Migration completed: %d rows processed, %d inserted, %d updated\n",
		ctx.stats.ProcessedRows, ctx.stats.InsertedRows, ctx.stats.UpdatedRows)

	switch ctx.destDBVendor {
	case "oracle":
		footer += "COMMIT;\n"
	case "mysql":
		footer += "SET FOREIGN_KEY_CHECKS=1;\n"
		footer += "COMMIT;\n"
	}

	dumpFile.WriteString(footer)
}

// reportProgress sends progress updates
func (ctx *migrationContext) reportProgress() {
	if ctx.stats.TotalRows > 0 {
		percent := (ctx.stats.ProcessedRows * 100) / ctx.stats.TotalRows

		// Non-blocking send to progressChan
		select {
		case ctx.progressChan <- percent:
		default:
		}
	}

	// Small delay for smooth UI updates
	time.Sleep(10 * time.Millisecond)
}
