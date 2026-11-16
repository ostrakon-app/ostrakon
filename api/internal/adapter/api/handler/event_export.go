package handler

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/hoka/becounted/internal/adapter/api/dto"
	"github.com/hoka/becounted/internal/adapter/api/middleware"
	"github.com/hoka/becounted/internal/core/domain"
	"github.com/hoka/becounted/internal/core/service"
)

// exportFlushEvery is the number of rows written between flushes to the client.
const exportFlushEvery = 500

// ExportEvents handles GET /api/v1/triggers/:id/events/export
// @Summary      Export events as CSV
// @Description  Streams the events of a trigger as CSV (columns: time, trigger_id, metadata as compact JSON). Same from/to/filter as the events list. Range is capped at 31 days. Cells starting with =, +, -, @, tab or CR are prefixed with ' to neutralize spreadsheet formula injection. Requires trigger:stats:{id} or trigger:stats:*
// @Tags         Events
// @Produce      text/csv
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        id      path      string             true   "Trigger ID (UUID)"
// @Param        from    query     string             false  "Start (default: now-1h). Supports relative time: now-1h, now-24h"
// @Param        to      query     string             false  "End (default: now). Supports relative time"
// @Param        filter  query     string             false  "JSON filter on metadata"
// @Success      200     {file}    file               "CSV stream"
// @Failure      400     {object}  dto.ErrorResponse  "Invalid request or range wider than 31 days"
// @Failure      401     {object}  dto.ErrorResponse  "Unauthorized"
// @Failure      403     {object}  dto.ErrorResponse  "Insufficient permissions"
// @Failure      404     {object}  dto.ErrorResponse  "Trigger not found"
// @Failure      500     {object}  dto.ErrorResponse  "Internal error"
// @Router       /triggers/{id}/events/export [get]
func (h *EventHandler) ExportEvents(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	triggerID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid trigger ID",
		})
	}

	var req dto.EventsExportRequest
	if err := c.QueryParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid query parameters",
		})
	}
	if req.From == "" {
		req.From = "now-1h"
	}
	if req.To == "" {
		req.To = "now"
	}

	var filter map[string]interface{}
	if req.Filter != "" {
		if err := json.Unmarshal([]byte(req.Filter), &filter); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid filter format",
			})
		}
	}

	export, err := h.eventService.PrepareEventsExport(c.Context(), auth.AccountID, triggerID, req.From, req.To, filter)
	if err != nil {
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found",
			})
		}
		if errors.Is(err, service.ErrTriggerForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "trigger does not belong to your account",
			})
		}
		if errors.Is(err, service.ErrExportRangeTooLarge) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "export range cannot exceed 31 days",
			})
		}
		if errors.Is(err, service.ErrInvalidTimeRange) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid from/to time range",
			})
		}
		slog.Error("prepare events export failed", "error", err, "trigger_id", triggerID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "export_failed",
			Message: "failed to export events",
		})
	}

	filename := exportFilename(export.TriggerName, export.From, export.To)
	c.Set(fiber.HeaderContentType, "text/csv; charset=utf-8")
	c.Set(fiber.HeaderContentDisposition, fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Set(fiber.HeaderCacheControl, "no-store")

	ctx := c.Context()
	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		cw := csv.NewWriter(w)
		rows := 0
		flush := func() error {
			cw.Flush()
			if err := cw.Error(); err != nil {
				return err
			}
			return w.Flush()
		}

		err := cw.Write([]string{"time", "trigger_id", "metadata"})
		if err == nil {
			err = export.Stream(ctx, func(e *domain.Event) error {
				if err := cw.Write(eventCSVRow(e)); err != nil {
					return err
				}
				rows++
				if rows%exportFlushEvery == 0 {
					return flush()
				}
				return nil
			})
		}
		if err == nil {
			err = flush()
		}
		if err != nil {
			// Headers are already sent: the body is truncated, all we can do is log.
			slog.Error("events export aborted", "error", err, "trigger_id", triggerID, "rows", rows)
		}
	})
	return nil
}

// eventCSVRow renders an event as CSV cells. Metadata is compact JSON, kept
// whole in a single cell.
func eventCSVRow(e *domain.Event) []string {
	meta := string(e.Metadata)
	var buf bytes.Buffer
	if err := json.Compact(&buf, e.Metadata); err == nil {
		meta = buf.String()
	}
	return []string{
		csvSafe(e.Time.UTC().Format(time.RFC3339Nano)),
		csvSafe(e.TriggerID.String()),
		csvSafe(meta),
	}
}

// csvSafe neutralizes spreadsheet formula injection: a cell starting with
// =, +, -, @, tab or CR is prefixed with a single quote.
func csvSafe(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	}
	return s
}

// exportFilename builds a header-safe attachment name:
// <trigger>-events-<from>-<to>.csv, with the trigger name reduced to [A-Za-z0-9._-].
func exportFilename(name string, from, to time.Time) string {
	var b strings.Builder
	lastDash := false
	for _, r := range name {
		if r < 128 && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_') {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	safe := strings.Trim(b.String(), "-.")
	if len(safe) > 64 {
		safe = strings.Trim(safe[:64], "-.")
	}
	if safe == "" {
		safe = "trigger"
	}
	const layout = "20060102T150405Z"
	return fmt.Sprintf("%s-events-%s-%s.csv", safe, from.UTC().Format(layout), to.UTC().Format(layout))
}
