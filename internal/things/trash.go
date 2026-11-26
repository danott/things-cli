package things

// ShowTrashScript opens Things on its Trash. The URL scheme's show has no
// id for the Trash; AppleScript's list does.
const ShowTrashScript AppleScript = `tell application "Things3"
	activate
	show list id "TMTrashListSource"
end tell`

// EmptyTrashScript deletes everything in the Trash for good.
const EmptyTrashScript AppleScript = `tell application "Things3" to empty trash`
