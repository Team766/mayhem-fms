// Copyright 2014 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)

package web

import (
	"github.com/Team254/cheesy-arena/field"
	"github.com/Team254/cheesy-arena/game"
	"github.com/Team254/cheesy-arena/model"
	"github.com/Team254/cheesy-arena/websocket"
	gorillawebsocket "github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestRefereePanel(t *testing.T) {
	web := setupTestWeb(t)

	recorder := web.getHttpResponse("/panels/referee")
	assert.Equal(t, 200, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "Referee Panel - Untitled Event - Cheesy Arena")
	assert.Contains(t, recorder.Body.String(), "Leave")
	assert.Contains(t, recorder.Body.String(), "Auto Bal")
	assert.Contains(t, recorder.Body.String(), "Crown")
	assert.Contains(t, recorder.Body.String(), "Scoring RP")
	assert.Contains(t, recorder.Body.String(), `crownPlacementLabels = ["-","Auto Floor","Auto First Shelf","Auto Top Shelf","Teleop Floor",`+
		`"Teleop First Shelf","Teleop Top Shelf","Teleop Stacked"];`)
	assert.Contains(t, recorder.Body.String(), `id="rulePickerOverlay"`)
	assert.Contains(t, recorder.Body.String(), `id="rulePickerCancelButton"`)
	assert.Contains(t, recorder.Body.String(), `id="rulePickerModeToggle"`)
	assert.Contains(t, recorder.Body.String(), `const foulRules = [`)
	// The page's script builds the tile picker from this payload, which still carries the full text.
	assert.Contains(t, recorder.Body.String(),
		`"Description":"Do not cross the midfield line into the opponents half during AUTO."`)
	assert.NotContains(t, recorder.Body.String(), "Coral")
	assert.NotContains(t, recorder.Body.String(), "Algae")
}

func TestRefereePanelFoulListRulePicker(t *testing.T) {
	web := setupTestWeb(t)
	web.arena.CurrentMatch.Red1, web.arena.CurrentMatch.Red2, web.arena.CurrentMatch.Red3 = 101, 102, 103
	web.arena.CurrentMatch.Blue1, web.arena.CurrentMatch.Blue2, web.arena.CurrentMatch.Blue3 = 104, 105, 106
	web.arena.RedRealtimeScore.CurrentScore.Fouls = []game.Foul{
		{TeamId: 101, IsMajor: false, RuleId: 0},
		{TeamId: 102, IsMajor: true, RuleId: 14}, // MA2601 (Major + RP)
	}
	web.arena.BlueRealtimeScore.CurrentScore.Fouls = []game.Foul{
		{TeamId: 104, IsMajor: false, RuleId: 4}, // G403 (Minor)
	}

	recorder := web.getHttpResponse("/panels/referee/foul_list")
	assert.Equal(t, 200, recorder.Code)
	body := recorder.Body.String()
	assert.Contains(t, body, `<select class="rule-select"`)
	assert.Contains(t, body, `openRulePicker('red', 0, false, 0)`)
	assert.Contains(t, body, "No Rule Selected")
	assert.Contains(t, body, `openRulePicker('red', 1, true, 14)`)
	assert.Contains(t, body, "MA2601 [+RP]:")
	assert.Contains(t, body, `openRulePicker('blue', 0, false, 4)`)
	assert.Contains(t, body, "G403:")

	options := ruleOptionTexts(body)
	// The options carry the short name, the rule number, the severity and the ranking-point marker.
	assert.Contains(t, options, "G403 [Minor Foul]: Midfield crossing during auto")
	assert.Contains(t, options, "MA2601 [Major Foul + RP]: Contacting opponent's balance beam")
	assert.Contains(t, options, "MA2602 [Major Foul + RP]: Contacting opponent on their beam")

	// No option falls back to the full manual wording.
	for _, rule := range game.GetAllRules() {
		for _, option := range options {
			assert.NotContains(t, option, rule.Description, "rule %s's option shows the full description",
				rule.RuleNumber)
		}
	}

	// Once a rule is chosen, the foul still shows its full description.
	assert.Contains(t, body, "MA2601 [+RP]: Contacting the opposing team's balance beam at during the endgame")
	assert.Contains(t, body, "G403: Do not cross the midfield line into the opponents half during AUTO.")
}

// Returns the text of each dropdown option in the foul list, with whitespace collapsed the way a browser renders it.
func ruleOptionTexts(body string) []string {
	matches := regexp.MustCompile(`(?s)<option[^>]*>(.*?)</option>`).FindAllStringSubmatch(body, -1)
	options := make([]string, 0, len(matches))
	for _, match := range matches {
		options = append(options, strings.Join(strings.Fields(match[1]), " "))
	}
	return options
}

func TestRefereePanelTwoVsTwo(t *testing.T) {
	web := setupTestWeb(t)

	recorder := web.getHttpResponse("/panels/referee")
	assert.Equal(t, 200, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "red3Card")
	assert.Contains(t, recorder.Body.String(), "blue3Card")
	assert.Contains(t, recorder.Body.String(), "team-3")

	web.arena.EventSettings.TwoVsTwoMode = true
	recorder = web.getHttpResponse("/panels/referee")
	assert.Equal(t, 200, recorder.Code)
	assert.NotContains(t, recorder.Body.String(), "red3Card")
	assert.NotContains(t, recorder.Body.String(), "blue3Card")
	assert.NotContains(t, recorder.Body.String(), "team-3")

	// Also check the foul list partial, which is a separate handler/data struct.
	web.arena.EventSettings.TwoVsTwoMode = false
	web.arena.CurrentMatch.Red1, web.arena.CurrentMatch.Red2, web.arena.CurrentMatch.Red3 = 101, 102, 103
	web.arena.CurrentMatch.Blue1, web.arena.CurrentMatch.Blue2, web.arena.CurrentMatch.Blue3 = 104, 105, 106
	web.arena.RedRealtimeScore.CurrentScore.Fouls = []game.Foul{{TeamId: 101}}
	recorder = web.getHttpResponse("/panels/referee/foul_list")
	assert.Equal(t, 200, recorder.Code)
	assert.Contains(t, recorder.Body.String(), "103")

	web.arena.EventSettings.TwoVsTwoMode = true
	recorder = web.getHttpResponse("/panels/referee/foul_list")
	assert.Equal(t, 200, recorder.Code)
	assert.NotContains(t, recorder.Body.String(), "103")
}

func TestRefereePanelWebsocket(t *testing.T) {
	web := setupTestWeb(t)

	server, wsUrl := web.startTestServer()
	defer server.Close()
	conn, _, err := gorillawebsocket.DefaultDialer.Dial(wsUrl+"/panels/referee/websocket", nil)
	assert.Nil(t, err)
	defer conn.Close()
	ws := websocket.NewTestWebsocket(conn)

	// Should get a few status updates right after connection.
	readWebsocketType(t, ws, "matchLoad")
	readWebsocketType(t, ws, "matchTime")
	readWebsocketType(t, ws, "realtimeScore")
	readWebsocketType(t, ws, "scoringStatus")

	// Test foul addition.
	addFoulData := struct {
		Alliance string
		IsMajor  bool
	}{"red", true}
	ws.Write("addFoul", addFoulData)
	addFoulData.IsMajor = false
	ws.Write("addFoul", addFoulData)
	addFoulData.Alliance = "blue"
	ws.Write("addFoul", addFoulData)
	readWebsocketType(t, ws, "arenaStatus")
	readWebsocketType(t, ws, "realtimeScore")
	readWebsocketType(t, ws, "realtimeScore")
	readWebsocketType(t, ws, "realtimeScore")
	if assert.Equal(t, 2, len(web.arena.RedRealtimeScore.CurrentScore.Fouls)) {
		assert.Equal(t, true, web.arena.RedRealtimeScore.CurrentScore.Fouls[0].IsMajor)
		assert.Equal(t, 0, web.arena.RedRealtimeScore.CurrentScore.Fouls[0].TeamId)
		assert.Equal(t, 0, web.arena.RedRealtimeScore.CurrentScore.Fouls[0].RuleId)
		assert.Equal(t, false, web.arena.RedRealtimeScore.CurrentScore.Fouls[1].IsMajor)
		assert.Equal(t, 0, web.arena.RedRealtimeScore.CurrentScore.Fouls[1].TeamId)
		assert.Equal(t, 0, web.arena.RedRealtimeScore.CurrentScore.Fouls[1].RuleId)
	}
	if assert.Equal(t, 1, len(web.arena.BlueRealtimeScore.CurrentScore.Fouls)) {
		assert.Equal(t, false, web.arena.BlueRealtimeScore.CurrentScore.Fouls[0].IsMajor)
		assert.Equal(t, 0, web.arena.BlueRealtimeScore.CurrentScore.Fouls[0].TeamId)
		assert.Equal(t, 0, web.arena.BlueRealtimeScore.CurrentScore.Fouls[0].RuleId)
	}
	assert.False(t, web.arena.RedRealtimeScore.FoulsCommitted)
	assert.False(t, web.arena.BlueRealtimeScore.FoulsCommitted)

	// Test foul mutation.
	modifyFoulData := struct {
		Alliance string
		Index    int
		TeamId   int
		RuleId   int
	}{}
	modifyFoulData.Alliance = "red"
	modifyFoulData.Index = 1
	ws.Write("toggleFoulType", modifyFoulData)
	readWebsocketType(t, ws, "realtimeScore")
	assert.Equal(t, true, web.arena.RedRealtimeScore.CurrentScore.Fouls[1].IsMajor)
	modifyFoulData.Index = 0
	modifyFoulData.TeamId = 256
	ws.Write("updateFoulTeam", modifyFoulData)
	readWebsocketType(t, ws, "realtimeScore")
	assert.Equal(t, 256, web.arena.RedRealtimeScore.CurrentScore.Fouls[0].TeamId)
	modifyFoulData.Alliance = "blue"
	modifyFoulData.RuleId = 3
	ws.Write("updateFoulRule", modifyFoulData)
	readWebsocketType(t, ws, "realtimeScore")
	assert.Equal(t, 3, web.arena.BlueRealtimeScore.CurrentScore.Fouls[0].RuleId)

	// Test foul deletion.
	modifyFoulData.Alliance = "blue"
	modifyFoulData.Index = 0
	ws.Write("deleteFoul", modifyFoulData)
	readWebsocketType(t, ws, "realtimeScore")
	assert.Equal(t, 0, len(web.arena.BlueRealtimeScore.CurrentScore.Fouls))
	modifyFoulData.Alliance = "red"
	modifyFoulData.Index = -1 // Invalid index.
	ws.Write("deleteFoul", modifyFoulData)
	assert.Equal(t, 2, len(web.arena.RedRealtimeScore.CurrentScore.Fouls))
	modifyFoulData.Alliance = "red"
	modifyFoulData.Index = 2 // Invalid index.
	ws.Write("deleteFoul", modifyFoulData)
	assert.Equal(t, 2, len(web.arena.RedRealtimeScore.CurrentScore.Fouls))
	modifyFoulData.Index = 1
	ws.Write("deleteFoul", modifyFoulData)
	readWebsocketType(t, ws, "realtimeScore")
	assert.Equal(t, 1, len(web.arena.RedRealtimeScore.CurrentScore.Fouls))

	// Test card setting.
	cardData := struct {
		Alliance string
		TeamId   int
		Card     string
	}{"red", 256, "yellow"}
	ws.Write("card", cardData)
	readWebsocketType(t, ws, "realtimeScore")
	cardData.Alliance = "blue"
	cardData.TeamId = 1680
	cardData.Card = "red"
	ws.Write("card", cardData)
	readWebsocketType(t, ws, "realtimeScore")
	time.Sleep(time.Millisecond * 10) // Allow some time for the command to be processed.
	if assert.Equal(t, 1, len(web.arena.RedRealtimeScore.Cards)) {
		assert.Equal(t, "yellow", web.arena.RedRealtimeScore.Cards["256"])
	}
	if assert.Equal(t, 1, len(web.arena.BlueRealtimeScore.Cards)) {
		assert.Equal(t, "red", web.arena.BlueRealtimeScore.Cards["1680"])
	}

	// Test card setting in a playoff match.
	web.arena.CurrentMatch.Type = model.Playoff
	web.arena.CurrentMatch.Red1 = 256
	web.arena.CurrentMatch.Red2 = 257
	web.arena.CurrentMatch.Red3 = 258
	web.arena.CurrentMatch.Blue1 = 1679
	web.arena.CurrentMatch.Blue2 = 1680
	web.arena.CurrentMatch.Blue3 = 1681
	cardData.Card = "yellow"
	ws.Write("card", cardData)
	readWebsocketType(t, ws, "realtimeScore")
	cardData.Alliance = "red"
	cardData.TeamId = 258
	cardData.Card = "red"
	ws.Write("card", cardData)
	readWebsocketType(t, ws, "realtimeScore")
	time.Sleep(time.Millisecond * 10) // Allow some time for the command to be processed.
	if assert.Equal(t, 3, len(web.arena.RedRealtimeScore.Cards)) {
		assert.Equal(t, "red", web.arena.RedRealtimeScore.Cards["256"])
		assert.Equal(t, "red", web.arena.RedRealtimeScore.Cards["257"])
		assert.Equal(t, "red", web.arena.RedRealtimeScore.Cards["258"])
	}
	if assert.Equal(t, 3, len(web.arena.BlueRealtimeScore.Cards)) {
		assert.Equal(t, "yellow", web.arena.BlueRealtimeScore.Cards["1679"])
		assert.Equal(t, "yellow", web.arena.BlueRealtimeScore.Cards["1680"])
		assert.Equal(t, "yellow", web.arena.BlueRealtimeScore.Cards["1681"])
	}

	// Test field reset and match committing.
	web.arena.CurrentMatch.Type = model.Test
	web.arena.MatchState = field.PostMatch
	ws.Write("signalReset", nil)
	time.Sleep(time.Millisecond * 10)
	assert.Equal(t, "fieldReset", web.arena.AllianceStationDisplayMode)
	assert.False(t, web.arena.RedRealtimeScore.FoulsCommitted)
	assert.False(t, web.arena.BlueRealtimeScore.FoulsCommitted)
	web.arena.AllianceStationDisplayMode = "logo"
	ws.Write("commitAndPost", nil)
	readWebsocketType(t, ws, "scoringStatus")
	messages := readWebsocketMultiple(t, ws, 3)
	assert.NotNil(t, messages["realtimeScore"])
	assert.NotNil(t, messages["scoringStatus"])
	assert.NotNil(t, messages["matchLoad"])
	assert.Equal(t, "score", web.arena.AudienceDisplayMode)
}
