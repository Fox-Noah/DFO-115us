package main

import (
	"dfolan/internal/aradpass"
	"dfolan/internal/attendance"
	"dfolan/internal/extradrop"
	"dfolan/internal/gamedata"
	"dfolan/internal/honeytime"
	"dfolan/internal/oracleresearch"
	"os"
	"strings"
)

// Operational activities share one policy for NOTI108 and runtime consumers.
// Unset values retain the upstream default; the normal profile declares local choices.
func activityEventEnabled(id uint16) bool {
	if activitySwitchOff("DFO_EVENT_INFO_ACTIVITY") {
		return false
	}
	var key string
	switch id {
	case uint16(attendance.EventID):
		key = "DFO_EVENT_INFO_ATTENDANCE"
	case uint16(honeytime.EventID):
		key = "DFO_EVENT_INFO_HONEYTIME"
	case uint16(aradpass.ClaimScheduleID), uint16(aradpass.AltScheduleID):
		key = "DFO_EVENT_INFO_ARADPASS"
	case extraDropEventID:
		return activitySwitchOn("DFO_EVENT_INFO_EXTRADROP")
	case simResearchEventID:
		return activitySwitchOn("DFO_EVENT_INFO_ORACLE685")
	}
	return !activitySwitchOff(key)
}

// Newly imported activities remain closed until explicitly selected. These
// process switches do not change the normal profile's existing local choices.
func activitySwitchOn(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "on", "1", "true":
		return true
	}
	return false
}

func activitySwitchOff(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "off", "0", "false":
		return true
	}
	return false
}

type operationalActivityCatalogs struct {
	attendance *attendance.Catalog
	honeyTime  *honeytime.Catalog
	aradPass   *aradpass.Catalog
	extraDrop  *extradrop.Catalog
	oracle685  *oracleresearch.Catalog
}

// Keep the imported source and saved ledgers intact. Disabled activities are not
// bound to sessions, so state pushes, ticking, activation and claims share the gate.
func runtimeActivityCatalogs(source *gamedata.Catalogs) operationalActivityCatalogs {
	var out operationalActivityCatalogs
	if source == nil {
		return out
	}
	if activityEventEnabled(uint16(attendance.EventID)) {
		out.attendance = source.Attendance
	}
	if activityEventEnabled(uint16(honeytime.EventID)) {
		out.honeyTime = source.HoneyTime
	}
	if activityEventEnabled(uint16(aradpass.ClaimScheduleID)) {
		out.aradPass = source.AradPass
	}
	if activityEventEnabled(extraDropEventID) {
		out.extraDrop = source.ExtraDrop
	}
	if activityEventEnabled(simResearchEventID) {
		out.oracle685 = source.Oracle685
	}
	return out
}
