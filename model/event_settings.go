// Copyright 2014 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)
//
// Model and datastore read/write methods for event-level configuration.

package model

import "strings"

// Configured here to avoid circular import dependencies.
var (
	sccDefaultUpCommands = []string{
		"configure terminal",
		"interface range gigabitEthernet 1/2-4",
		"no shutdown",
		"exit",
		"exit",
		"exit",
	}
	sccDefaultDownCommands = []string{
		"configure terminal",
		"interface range gigabitEthernet 1/2-4",
		"shutdown",
		"exit",
		"exit",
		"exit",
	}
)

// EventSettings holds the network settings shared with full Cheesy Arena, plus the current station assignment.
// Fields full Cheesy Arena stores that aren't listed here are kept intact on update by the table layer.
type EventSettings struct {
	Id                   int `db:"id"`
	ApAddress            string
	ApPassword           string
	ApChannel            int
	SwitchAddress        string
	SwitchPassword       string
	SCCManagementEnabled bool
	RedSCCAddress        string
	BlueSCCAddress       string
	SCCUsername          string
	SCCPassword          string

	// Full Cheesy Arena's commands for turning every team port on an SCC on and off. Chap Arena turns off only the ports
	// of stations being changed, using the SCCStation ports below, so these are unused here. They're kept so a database
	// created here still works in full Cheesy Arena.
	SCCUpCommands   string
	SCCDownCommands string

	// Interface each driver station plugs into on its alliance's SCC, for stations 1 to 3. Blank means the matching
	// network.DefaultSCCStationPorts entry.
	SCCStation1Port string
	SCCStation2Port string
	SCCStation3Port string

	// Used for any assigned station whose WPA key is left blank. Empty means there is no default.
	DefaultWpaKey string

	// File format for NetworkTables recordings, "wpilog" or "csv" (see field/recording.go). Empty in a database from
	// before the setting existed, which the field treats as "wpilog".
	RecordingFormat string

	// Where the overhead camera's server (Chap Cam) listens on the field network, as host or host:port, for example
	// 10.0.100.20:8000. The team page passes /cam/ on to it (see web/camera.go). Empty means there is no camera.
	CameraAddress string

	// Team IDs last applied to R1, R2, R3, B1, B2, B3 (0 means empty). Restored on startup so a restart doesn't wipe
	// the access point.
	StationTeamIds [6]int
}

func (database *Database) GetEventSettings() (*EventSettings, error) {
	allEventSettings, err := database.eventSettingsTable.getAll()
	if err != nil {
		return nil, err
	}
	if len(allEventSettings) == 1 {
		eventSettings := allEventSettings[0]
		return &eventSettings, nil
	}

	// Database record doesn't exist yet; create it now.
	eventSettings := EventSettings{
		ApChannel:       36,
		SCCUpCommands:   strings.Join(sccDefaultUpCommands, "\n"),
		SCCDownCommands: strings.Join(sccDefaultDownCommands, "\n"),
	}

	if err := database.eventSettingsTable.create(&eventSettings); err != nil {
		return nil, err
	}
	return &eventSettings, nil
}

func (database *Database) UpdateEventSettings(eventSettings *EventSettings) error {
	return database.eventSettingsTable.update(eventSettings)
}
