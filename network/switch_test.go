// Copyright 2014 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)

package network

import (
	"bytes"
	"fmt"
	"github.com/Team254/cheesy-arena/model"
	"github.com/stretchr/testify/assert"
	"net"
	"strings"
	"testing"
	"time"
)

// Each case rewrites every station's VLAN. web/ethernet_e2e_test.go covers working out which stations need it from the
// switch's running config.
func TestConfigureSwitch(t *testing.T) {
	newSwitch := func(port int) *Switch {
		return NewSwitch(
			"127.0.0.1", "password",
			SwitchOptions{Port: port, PauseDuration: time.Millisecond, BackoffDuration: time.Millisecond},
		)
	}
	allStations := [6]bool{true, true, true, true, true, true}
	sw := newSwitch(9050)
	assert.Equal(t, "UNKNOWN", sw.Status)
	var command1, command2 string
	expectedResetCommand := "password\nenable\npassword\nterminal length 0\nconfig terminal\n" +
		"interface Vlan10\nno ip address\nno ip dhcp pool dhcp10\n" +
		"interface Vlan20\nno ip address\nno ip dhcp pool dhcp20\n" +
		"interface Vlan30\nno ip address\nno ip dhcp pool dhcp30\n" +
		"interface Vlan40\nno ip address\nno ip dhcp pool dhcp40\n" +
		"interface Vlan50\nno ip address\nno ip dhcp pool dhcp50\n" +
		"interface Vlan60\nno ip address\nno ip dhcp pool dhcp60\n" +
		"end\nexit\n"

	// Should remove all previous VLANs and do nothing else if current configuration is blank.
	mockTelnet(t, sw.port, &command1, &command2)
	assert.Nil(t, sw.ConfigureTeamEthernet([6]*model.Team{nil, nil, nil, nil, nil, nil}, allStations))
	assert.Equal(t, expectedResetCommand, command1)
	assert.Equal(t, "", command2)
	assert.Equal(t, "ACTIVE", sw.Status)

	// Should configure one team if only one is present.
	sw = newSwitch(9051)
	mockTelnet(t, sw.port, &command1, &command2)
	assert.Nil(t, sw.ConfigureTeamEthernet([6]*model.Team{nil, nil, nil, nil, {Id: 254}, nil}, allStations))
	assert.Equal(t, expectedResetCommand, command1)
	assert.Equal(
		t,
		"password\nenable\npassword\nterminal length 0\nconfig terminal\n"+
			"ip dhcp excluded-address 10.2.54.1 10.2.54.19\nip dhcp excluded-address 10.2.54.200 10.2.54.254\nip dhcp pool dhcp50\n"+
			"network 10.2.54.0 255.255.255.0\ndefault-router 10.2.54.4\n"+
			"option 121 hex 180a.0064.0a02.3604\noption 249 hex 180a.0064.0a02.3604\nlease 7\n"+
			"interface Vlan50\nip address 10.2.54.4 255.255.255.0\n"+
			"end\nexit\n",
		command2,
	)

	// Should configure all teams if all are present.
	sw = newSwitch(9052)
	mockTelnet(t, sw.port, &command1, &command2)
	assert.Nil(
		t,
		sw.ConfigureTeamEthernet(
			[6]*model.Team{{Id: 1114}, {Id: 254}, {Id: 296}, {Id: 1503}, {Id: 1678}, {Id: 1538}}, allStations,
		),
	)
	assert.Equal(t, expectedResetCommand, command1)
	assert.Equal(
		t,
		"password\nenable\npassword\nterminal length 0\nconfig terminal\n"+
			"ip dhcp excluded-address 10.11.14.1 10.11.14.19\nip dhcp excluded-address 10.11.14.200 10.11.14.254\nip dhcp pool dhcp10\n"+
			"network 10.11.14.0 255.255.255.0\ndefault-router 10.11.14.4\n"+
			"option 121 hex 180a.0064.0a0b.0e04\noption 249 hex 180a.0064.0a0b.0e04\nlease 7\n"+
			"interface Vlan10\nip address 10.11.14.4 255.255.255.0\n"+
			"ip dhcp excluded-address 10.2.54.1 10.2.54.19\nip dhcp excluded-address 10.2.54.200 10.2.54.254\nip dhcp pool dhcp20\n"+
			"network 10.2.54.0 255.255.255.0\ndefault-router 10.2.54.4\n"+
			"option 121 hex 180a.0064.0a02.3604\noption 249 hex 180a.0064.0a02.3604\nlease 7\n"+
			"interface Vlan20\nip address 10.2.54.4 255.255.255.0\n"+
			"ip dhcp excluded-address 10.2.96.1 10.2.96.19\nip dhcp excluded-address 10.2.96.200 10.2.96.254\nip dhcp pool dhcp30\n"+
			"network 10.2.96.0 255.255.255.0\ndefault-router 10.2.96.4\n"+
			"option 121 hex 180a.0064.0a02.6004\noption 249 hex 180a.0064.0a02.6004\nlease 7\n"+
			"interface Vlan30\nip address 10.2.96.4 255.255.255.0\n"+
			"ip dhcp excluded-address 10.15.3.1 10.15.3.19\nip dhcp excluded-address 10.15.3.200 10.15.3.254\nip dhcp pool dhcp40\n"+
			"network 10.15.3.0 255.255.255.0\ndefault-router 10.15.3.4\n"+
			"option 121 hex 180a.0064.0a0f.0304\noption 249 hex 180a.0064.0a0f.0304\nlease 7\n"+
			"interface Vlan40\nip address 10.15.3.4 255.255.255.0\n"+
			"ip dhcp excluded-address 10.16.78.1 10.16.78.19\nip dhcp excluded-address 10.16.78.200 10.16.78.254\nip dhcp pool dhcp50\n"+
			"network 10.16.78.0 255.255.255.0\ndefault-router 10.16.78.4\n"+
			"option 121 hex 180a.0064.0a10.4e04\noption 249 hex 180a.0064.0a10.4e04\nlease 7\n"+
			"interface Vlan50\nip address 10.16.78.4 255.255.255.0\n"+
			"ip dhcp excluded-address 10.15.38.1 10.15.38.19\nip dhcp excluded-address 10.15.38.200 10.15.38.254\nip dhcp pool dhcp60\n"+
			"network 10.15.38.0 255.255.255.0\ndefault-router 10.15.38.4\n"+
			"option 121 hex 180a.0064.0a0f.2604\noption 249 hex 180a.0064.0a0f.2604\nlease 7\n"+
			"interface Vlan60\nip address 10.15.38.4 255.255.255.0\n"+
			"end\nexit\n",
		command2,
	)
}

func TestHasDhcpSnooping(t *testing.T) {
	// As the field's 3560 prints them, with the CRLF line endings it sends over Telnet.
	snooping := "ip dhcp snooping vlan 10,20,30,40,50,60\r\nno ip dhcp snooping information option\r\nip dhcp snooping\r\n"
	for _, tc := range []struct {
		name   string
		output string
		want   bool
	}{
		{"on", "ip routing\r\n" + snooping + "!\r\n", true},
		{"off", "ip routing\r\n!\r\n", false},
		{"other VLANs", strings.Replace(snooping, "10,20,30,40,50,60", "10,20,30", 1), false},
		{"adding option 82", strings.Replace(snooping, "no ip dhcp snooping information option\r\n", "", 1), false},
		{"configured but not enabled", strings.Replace(snooping, "ip dhcp snooping\r\n", "", 1), false},
	} {
		t.Run(tc.name, func(t *testing.T) { assert.Equal(t, tc.want, hasDhcpSnooping(tc.output)) })
	}
}

func mockTelnet(t *testing.T, port int, command1 *string, command2 *string) {
	go func() {
		ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
		assert.Nil(t, err)
		defer ln.Close()
		*command1 = ""
		*command2 = ""

		// Fake the first connection.
		conn1, err := ln.Accept()
		assert.Nil(t, err)
		conn1.SetReadDeadline(time.Now().Add(10 * time.Millisecond))
		var reader bytes.Buffer
		reader.ReadFrom(conn1)
		*command1 = reader.String()
		conn1.Close()

		// Fake the second connection.
		conn2, err := ln.Accept()
		assert.Nil(t, err)
		conn2.SetReadDeadline(time.Now().Add(10 * time.Millisecond))
		reader.Reset()
		reader.ReadFrom(conn2)
		*command2 = reader.String()
		conn2.Close()
	}()
	time.Sleep(100 * time.Millisecond) // Give it some time to open the socket.
}
