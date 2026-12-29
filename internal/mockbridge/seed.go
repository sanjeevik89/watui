package mockbridge

import "time"

// Demo data. Names are fictional; numbers use the reserved 555-01xx range.
const (
	priya  = "15550100101"
	marcus = "15550100102"
	elena  = "15550100103"
	tomas  = "15550100104"
	aisha  = "15550100105"
	jonas  = "15550100106"
	mei    = "15550100107"
	sam    = "15550100108"
	lucia  = "15550100109"
	nora   = "15550100110"
	ravi   = "15550100111"
	stray  = "15550100150" // group member who is not in your contacts
	parcel = "15550100160" // business accounts
	bank   = "15550100161"
	cold   = "15550100199" // direct chat with no saved name

	groupPlatform = "120363000000000001@g.us"
	groupFamily   = "120363000000000002@g.us"
	groupHikers   = "120363000000000003@g.us"
	groupBooks    = "120363000000000004@g.us"
	groupFlat     = "120363000000000005@g.us"
	groupRiver    = "120363000000000006@g.us" // a group in a community
	groupOld      = "120363000000000007@g.us" // archived on "your phone"

	statusBroadcast = "status@broadcast" // where WhatsApp delivers status updates
	channelTipsID   = "120363000000000099"
	channelTips     = channelTipsID + "@newsletter" // a channel: posts as itself, no contact behind it
)

func dm(number string) string { return number + "@s.whatsapp.net" }

var chatterLines = []string{
	"Are we still on for tomorrow?",
	"Just landed ✈️",
	"Can someone review my PR when they get a minute?",
	"Running 10 minutes late, sorry!",
	"That's hilarious 😂",
	"Sent you the details by email.",
	"Who's bringing snacks?",
	"Deploy is green, nice work everyone.",
	"Call you in 5?",
	"Happy Friday! 🎉",
}

// seed fills s with chats and messages whose times are relative to now.
func seed(s *Server, now time.Time) {
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	day := 24 * time.Hour

	chats := []Chat{
		{JID: dm(priya), Name: "Priya Raman"},
		{JID: dm(marcus), Name: "Marcus Chen"},
		{JID: dm(elena), Name: "Elena García"},
		{JID: dm(tomas), Name: "Tomás Silva"},
		{JID: dm(aisha), Name: "Aisha Bello"},
		{JID: dm(jonas), Name: "Jonas Weber"},
		{JID: dm(mei), Name: "Mei Tanaka"},
		{JID: dm(sam), Name: "Sam Okafor"},
		{JID: dm(lucia), Name: "Lucía Romero"},
		{JID: dm(cold)},
		{JID: groupPlatform, Name: "Platform Team", IsGroup: true, Members: []string{marcus, jonas, aisha, stray}},
		{JID: groupFamily, Name: "Family", IsGroup: true, Members: []string{nora, ravi}},
		// Muted on "your phone": always, and for the next 8 hours
		{JID: groupHikers, Name: "Weekend Hikers", IsGroup: true, Members: []string{tomas, elena, sam}, MutedUntil: -1},
		{JID: groupBooks, Name: "Book Club", IsGroup: true, Members: []string{mei, lucia, priya},
			MutedUntil: now.Add(8 * time.Hour).Unix()},
		{JID: groupFlat, Name: "Flat 4B", IsGroup: true, Members: []string{jonas, ravi}},
		// A community's group (key 7), and a group archived on "your phone" (key 6)
		{JID: groupRiver, Name: "Riverside Residents", IsGroup: true, IsCommunity: true, Members: []string{elena, sam}},
		{JID: groupOld, Name: "Old Project", IsGroup: true, IsArchived: true, Members: []string{marcus, aisha}},
		{JID: statusBroadcast, Name: "Status"},
		{JID: channelTips, Name: "Terminal Tips"},
		// WhatsApp Business accounts: listed under Updates, still conversations
		{JID: dm(parcel), Name: "Swift Parcel", IsBusiness: true},
		{JID: dm(bank), Name: "Northwind Bank", IsBusiness: true},
	}
	for _, c := range chats {
		cc := c
		s.chats[c.JID] = &cc
	}

	type m = Message
	add := func(chat string, msgs ...m) {
		for _, msg := range msgs {
			msg.ChatJID = chat
			s.add(msg)
		}
	}

	add(dm(priya),
		m{From: priya, Text: "Hey! Are you around this weekend?", Time: ago(day + 3*time.Hour)},
		m{FromMe: true, Text: "Mostly, Saturday is free. What's up?", Time: ago(day + 2*time.Hour + 50*time.Minute)},
		m{From: priya, Text: "Thinking of trying that new ramen place near the station 🍜", Time: ago(day + 2*time.Hour + 45*time.Minute)},
		m{FromMe: true, Text: "I'm in. 7pm?", Time: ago(day + 2*time.Hour + 40*time.Minute)},
		m{From: priya, Text: "Perfect, I'll book a table for four. Mei and Sam might join.", Time: ago(day + 2*time.Hour + 38*time.Minute)},
		m{From: priya, MediaType: "image", Filename: "ramen-menu.jpg", Time: ago(2*time.Hour + 10*time.Minute)},
		m{From: priya, Text: "This is the menu, the spicy miso looks amazing", Time: ago(2*time.Hour + 9*time.Minute)},
		m{FromMe: true, Text: "Oh nice, I'm getting the tonkotsu", QuotedText: "This is the menu, the spicy miso looks amazing", QuotedFrom: priya, Time: ago(2 * time.Hour)},
		m{From: priya, Text: "Booked! Saturday 7pm, table under my name.", Time: ago(14 * time.Minute)},
		m{From: priya, Text: "Can you let Sam know? I don't have his new number.", Time: ago(13 * time.Minute)},
	)
	s.chats[dm(priya)].Unread = 2

	add(dm(marcus),
		m{From: marcus, Text: "Morning! Did you get a chance to look at the roadmap draft?", Time: ago(3 * time.Hour)},
		m{FromMe: true, Text: "Halfway through. The migration timeline feels tight for Q1.", Time: ago(2*time.Hour + 40*time.Minute)},
		m{From: marcus, Text: "Agreed. I moved the database cut-over to February and split the auth work into two phases so the team isn't blocked on the vendor review. Let me know if that reads better.", Time: ago(2*time.Hour + 30*time.Minute)},
		m{From: marcus, MediaType: "document", Filename: "Q1-roadmap-v3.pdf", Time: ago(2*time.Hour + 29*time.Minute)},
		m{FromMe: true, Text: "Much better. I'll leave comments by end of day.", Time: ago(40 * time.Minute)},
	)

	add(dm(elena),
		m{From: elena, Text: "Look who learned to swim! 🐶", Time: ago(day + 6*time.Hour)},
		m{From: elena, MediaType: "video", Filename: "pepper-pool.mp4", Time: ago(day + 6*time.Hour)},
		m{FromMe: true, Text: "Hahaha she looks so proud", Time: ago(day + 5*time.Hour)},
		m{From: elena, MediaType: "audio", Filename: "voice-note.ogg", Time: ago(day + 4*time.Hour)},
	)

	add(dm(tomas),
		m{FromMe: true, Text: "Thanks for the bike pump, I'll drop it off Thursday", Time: ago(3*day + 2*time.Hour)},
		m{From: tomas, Text: "No rush 👍", Time: ago(3*day + time.Hour)},
	)

	add(dm(aisha),
		m{From: aisha, Text: "Quick one: is the staging cluster down for you too?", Time: ago(25 * time.Minute)},
	)
	s.chats[dm(aisha)].Unread = 1

	add(dm(jonas),
		m{From: jonas, Text: "Rent for December is in the flat group", Time: ago(2*day + 4*time.Hour)},
		m{FromMe: true, Text: "Paid, thanks for sorting it", Time: ago(2*day + 3*time.Hour)},
	)

	add(dm(mei),
		m{From: mei, MediaType: "image", Filename: "view-once.jpg", ViewOnce: true, Time: ago(5*day + 2*time.Hour)},
		m{From: mei, Text: "Finished the book. That ending!!", Time: ago(5*day + time.Hour)},
		m{FromMe: true, Text: "No spoilers, I'm two chapters behind 🙈", Time: ago(5 * day)},
	)

	add(dm(sam),
		m{From: sam, Text: "New number, save this one", Time: ago(6 * day)},
	)

	add(dm(lucia),
		m{From: lucia, Text: "Forward this to everyone you know ✨", ForwardingScore: 6, Time: ago(10*day + time.Hour)},
		m{From: lucia, Text: "Feliz cumpleaños! 🎂 Hope you have a great day", Time: ago(10 * day)},
		m{FromMe: true, Text: "Gracias Lucía! ❤️", Time: ago(10*day - time.Hour)},
	)

	add(dm(cold),
		m{From: cold, Text: "Hi, this is the courier. I'm outside with your parcel.", Time: ago(4*day + 2*time.Hour)},
		m{FromMe: true, Text: "Coming down now, thanks!", Time: ago(4*day + 2*time.Hour - 2*time.Minute)},
	)

	add(groupPlatform,
		m{From: jonas, Text: "Standup notes are in the doc. Main blocker is the flaky integration suite.", Time: ago(day + 5*time.Hour)},
		m{From: marcus, Text: "I'll pair with Aisha on that today.", Time: ago(day + 5*time.Hour - 5*time.Minute)},
		m{From: aisha, Text: "Found it: the test server binds a fixed port, so parallel runs collide.", Time: ago(day + 2*time.Hour)},
		m{FromMe: true, Text: "Nice catch. Can we switch it to port 0 and read the address back?", Time: ago(day + 2*time.Hour - 10*time.Minute)},
		m{From: aisha, Text: "Already on it, PR coming up.", QuotedText: "Nice catch. Can we switch it to port 0 and read the address back?", QuotedFromMe: true, Time: ago(day + 2*time.Hour - 12*time.Minute)},
		m{From: stray, Text: "Hi all, I'm the new SRE contractor. Marcus added me. 👋", Time: ago(4 * time.Hour)},
		m{From: marcus, Text: "Welcome! Docs are pinned in the channel description.", QuotedText: "Hi all, I'm the new SRE contractor. Marcus added me. 👋", QuotedFrom: stray, Time: ago(4*time.Hour - 3*time.Minute)},
		m{From: marcus, Text: "@You can take a look at the test logs?", MentionedMe: true, Time: ago(75 * time.Minute)},
		m{From: jonas, MediaType: "image", Filename: "latency-dashboard.png", Time: ago(50 * time.Minute)},
		m{From: jonas, Text: "p99 latency doubled after the 14:00 deploy. Anyone else seeing this?", Time: ago(49 * time.Minute)},
		m{From: aisha, Text: "Yes, same on the EU cluster. Rolling back now.", Time: ago(45 * time.Minute)},
		m{From: marcus, Text: "Thanks Aisha. Let's do a quick retro tomorrow at 10.", Time: ago(30 * time.Minute)},
		m{From: aisha, Text: "Rollback done, graphs are back to normal ✅", Time: ago(8 * time.Minute)},
	)
	s.chats[groupPlatform].Unread = 5

	add(groupFamily,
		m{From: nora, Text: "Dinner at ours on Sunday? Dad is making paella", Time: ago(5 * time.Hour)},
		m{From: ravi, Text: "Count me in!", Time: ago(4*time.Hour + 30*time.Minute)},
		m{FromMe: true, Text: "Yes please, I'll bring dessert 🍰", Time: ago(4 * time.Hour)},
		m{From: nora, Text: "Lovely ❤️ 1pm", QuotedText: "Yes please, I'll bring dessert 🍰", QuotedFromMe: true, Time: ago(3*time.Hour + 50*time.Minute)},
	)

	add(groupHikers,
		m{From: tomas, Text: "Trail conditions look good for Saturday", Time: ago(day + 8*time.Hour)},
		m{From: elena, MediaType: "image", Filename: "summit.jpg", Time: ago(day + 7*time.Hour)},
		m{From: sam, Text: "That view though 😍", Time: ago(day + 7*time.Hour - 20*time.Minute)},
	)

	add(groupBooks,
		m{From: mei, Text: "Next pick: \"The Left Hand of Darkness\"?", Time: ago(4*day + 3*time.Hour)},
		m{From: lucia, Text: "Yes! Been meaning to read it.", Time: ago(4*day + 2*time.Hour)},
		m{From: priya, Text: "+1", Time: ago(4*day + time.Hour)},
	)

	add(groupFlat,
		m{From: jonas, Text: "Boiler service is booked for the 12th, someone needs to be home 9-12", Time: ago(8 * day)},
		m{From: ravi, Text: "I'm WFH that day, I'll be around", Time: ago(8*day - time.Hour)},
	)

	add(groupRiver,
		m{From: elena, Text: "The street party is on for Saturday from noon", Time: ago(2*day + 3*time.Hour)},
		m{From: sam, Text: "I can bring the folding tables", Time: ago(2*day + 2*time.Hour)},
	)

	add(groupOld,
		m{From: marcus, Text: "Final report is in the shared drive", Time: ago(9 * day)},
		m{From: aisha, Text: "Thanks all, closing this group out", Time: ago(9*day - time.Hour)},
	)

	// Status updates: each message is a different person's status
	add(statusBroadcast,
		m{From: marcus, Text: "Sprint demo went great today 🚀", Time: ago(95 * time.Minute)},
		m{From: elena, MediaType: "video", Filename: "pepper-beach.mp4", Time: ago(40 * time.Minute)},
		m{From: priya, MediaType: "image", Filename: "ramen-night.jpg", Time: ago(18 * time.Minute)},
	)
	s.chats[statusBroadcast].Unread = 2

	// A channel: every post is the channel's own, from its ID
	add(channelTips,
		m{From: channelTipsID, Text: "Tip: Ctrl+R searches your shell history as you type", Time: ago(day + time.Hour)},
		m{From: channelTipsID, MediaType: "image", Filename: "tmux-cheatsheet.png", Time: ago(6 * time.Hour)},
		m{From: channelTipsID, Text: "New post: ten git aliases worth keeping", Time: ago(55 * time.Minute)},
	)
	s.chats[channelTips].Unread = 3

	// Businesses write to you, and you can answer them
	add(dm(parcel),
		m{From: parcel, Text: "Your parcel SP-2941 has been dispatched.", Time: ago(day + 2*time.Hour)},
		m{FromMe: true, Text: "Can you leave it with the neighbour at 4A?", Time: ago(day + time.Hour)},
		m{From: parcel, Text: "Noted. Your parcel SP-2941 is out for delivery today, 2–4 pm.", Time: ago(35 * time.Minute)},
	)
	add(dm(bank),
		m{From: bank, MediaType: "document", Filename: "statement-november.pdf", Time: ago(3 * day)},
		m{From: bank, Text: "Your card ending 4821 was used for $12.40 at Corner Cafe.", Time: ago(5 * time.Hour)},
	)
}
