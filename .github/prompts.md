WaTUI Copilot Prompts

Adding Media Support

"Reference the .copilot/architecture.md file. I need to handle image messages. Update the newMsgMsg handler in Update to detect if a message is an image. If it is, render a placeholder text '[IMAGE]' in the chat history using a distinct lipgloss style."

Implementing Group Chats

"How would I modify the Contact struct and the SQLite query to support Group JIDs (ending in @g.us)? Ensure the View renders group participant names in a different color."

Adding Scrolling

"The chat viewport is currently static. Implement the Update logic to handle PgUp and PgDown keys to scroll the viewport.Model."

Handling Reconnection

"Create a tea.Cmd that handles the events.Disconnected event from WhatsMeow. It should update the model to show a red 'Reconnecting...' banner in the header until events.Connected is received."