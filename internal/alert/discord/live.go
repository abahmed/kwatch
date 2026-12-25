package discord

import (
	"context"
	"net/url"

	discordgo "github.com/bwmarrin/discordgo"

	"github.com/abahmed/kwatch/internal/alert/livemsg"
)

// An incident is one Discord message, edited as it changes
// (livemsg.Book); an edit notifies nobody.

// updateRoom is the share of the embed limit kept for the latest update.
const updateRoom = maxEmbedTotal / 3

// Post implements livemsg.Channel. A webhook cannot reply to a message,
// so replyTo is not used.
func (d *Discord) Post(
	ctx context.Context, v livemsg.View, _ string,
) (string, error) {
	sent, err := d.execute(ctx, &discordgo.WebhookParams{
		AllowedMentions: noMentions(), Embeds: d.viewEmbeds(v)})
	if err != nil || sent == nil {
		return "", err
	}
	return sent.ID, nil
}

// Edit implements livemsg.Channel.
func (d *Discord) Edit(
	ctx context.Context, id string, v livemsg.View,
) error {
	note, options := d.sendOptions(ctx)
	embeds := d.viewEmbeds(v)
	err := d.edit(d.id, d.token, id, d.threadID, &discordgo.WebhookEdit{
		AllowedMentions: noMentions(), Embeds: &embeds}, options...)
	return note.apply(wrapDiscordRateLimit(err))
}

// viewEmbeds is the announcement, then the latest update as a second
// embed. Discord's limit is for all embeds of a message together.
func (d *Discord) viewEmbeds(v livemsg.View) []*discordgo.MessageEmbed {
	now := d.clockSource.Now()
	if v.Latest == nil {
		return []*discordgo.MessageEmbed{
			incidentEmbed(v.Root, d.clusterName, now, maxEmbedTotal)}
	}
	root := incidentEmbed(v.Root, d.clusterName, now,
		maxEmbedTotal-updateRoom)
	// The time belongs to the update.
	root.Timestamp = ""
	return []*discordgo.MessageEmbed{root,
		incidentEmbed(*v.Latest, d.clusterName, now, updateRoom)}
}

// edit rewrites a webhook's message. The library's own call cannot name
// the thread the message is in.
func (s sessionSource) edit(
	webhookID, token, id, threadID string, data *discordgo.WebhookEdit,
	options ...discordgo.RequestOption,
) error {
	session, err := s.session()
	if err != nil {
		return err
	}
	target := discordgo.EndpointWebhookMessage(webhookID, token, id)
	if threadID != "" {
		target += "?thread_id=" + url.QueryEscape(threadID)
	}
	_, err = session.RequestWithBucketID("PATCH", target, data,
		discordgo.EndpointWebhookToken("", ""), options...)
	return err
}

// DisableThreads implements api.ThreadSwitch: every update is a message
// of its own.
func (d *Discord) DisableThreads() { d.live.Disable() }

// SnapshotThreads implements delivery.ThreadStateProvider.
func (d *Discord) SnapshotThreads() map[string]string {
	return d.live.Snapshot()
}

// RestoreThreads implements delivery.ThreadStateProvider.
func (d *Discord) RestoreThreads(saved map[string]string) {
	d.live.Restore(saved)
}
