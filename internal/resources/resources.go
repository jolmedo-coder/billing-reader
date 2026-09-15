// Package resources detects system capabilities (CPU, memory) to determine
// optimal concurrency settings for OCR processing.
package resources

import (
	"fmt"
	"runtime"

	"github.com/shirou/gopsutil/v4/mem"
)

const (
	// Estimated memory required per OCR worker in bytes.
	// Based on: rendered pages (~100-200MB) + Tesseract engine (~100MB).
	// This is conservative to prevent OOM on systems with limited RAM.
	memoryPerWorker = 400 * 1024 * 1024 // 400 MB

	// Safety margin: don't use more than this fraction of available RAM.
	memorySafetyFactor = 0.75
)

// WorkerCount calculates the optimal number of concurrent OCR workers based on
// available CPU cores and memory. Returns at least 1.
func WorkerCount() int {
	cpuCount := runtime.NumCPU()

	// Try to get available memory; if it fails, just use CPU count
	memInfo, err := mem.VirtualMemory()
	if err != nil {
		// Fallback: use all CPUs if we can't check memory
		return max(1, cpuCount)
	}

	// Calculate how many workers we can safely run based on available RAM
	safeRAM := float64(memInfo.Available) * memorySafetyFactor
	memBasedLimit := int(safeRAM / float64(memoryPerWorker))

	// Use the lower of CPU count or memory-based limit
	workers := min(cpuCount, memBasedLimit)

	// Ensure at least 1 worker
	return max(1, workers)
}

// SystemInfo returns a human-readable summary of system resources.
func SystemInfo() string {
	cpuCount := runtime.NumCPU()

	memInfo, err := mem.VirtualMemory()
	if err != nil {
		return "System info unavailable"
	}

	availableGB := float64(memInfo.Available) / (1024 * 1024 * 1024)
	totalGB := float64(memInfo.Total) / (1024 * 1024 * 1024)

	return fmt.Sprintf("%d CPUs, %.1f GB / %.1f GB RAM available",
		cpuCount, availableGB, totalGB)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
