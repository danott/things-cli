package things

import "testing"

func TestAppleScriptBuilders(t *testing.T) {
	cases := []struct {
		got  AppleScript
		want string
	}{
		{CreateTag(`x"y`, "p"), `tell application "Things3" to make new tag with properties {name:"x\"y", parent tag:tag "p"}`},
		{CreateTag("plain", ""), `tell application "Things3" to make new tag with properties {name:"plain"}`},
		{RenameTag(`a\b`, "line1\nline2"), `tell application "Things3" to set name of tag "a\\b" to "line1\nline2"`},
		{DeleteTag(`i"d`), `tell application "Things3" to delete tag id "i\"d"`},
		{CreateArea(`" & (do shell script "x") & "`), `tell application "Things3" to make new area with properties {name:"\" & (do shell script \"x\") & \""}`},
		{RenameArea("A", "B"), `tell application "Things3" to set name of area "A" to "B"`},
		{DeleteArea("A"), `tell application "Things3" to delete area id "A"`},
		{CompleteTodo(`ab"c`), `tell application "Things3" to set status of to do id "ab\"c" to completed`},
		{CancelTodo("ID"), `tell application "Things3" to set status of to do id "ID" to canceled`},
		{DeleteTodo("ID"), `tell application "Things3" to move to do id "ID" to list "Trash"`},
		{CompleteProject("P"), `tell application "Things3" to set status of project id "P" to completed`},
		{CancelProject("P"), `tell application "Things3" to set status of project id "P" to canceled`},
		{DeleteProject("P"), `tell application "Things3" to delete project id "P"`},
		{LogCompletedScript, `tell application "Things3" to log completed now`},
	}
	for _, c := range cases {
		if string(c.got) != c.want {
			t.Errorf("got  %s\nwant %s", c.got, c.want)
		}
	}
}
