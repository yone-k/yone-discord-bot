package httptransport

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	api "github.com/yone-k/yone-discord-bot/backend/internal/transport/http/generated"
)

func channelVersion(id string, channel, items any) (api.ChannelVersion, error) {
	data, err := json.Marshal([2]any{channel, items})
	if err != nil {
		return api.ChannelVersion{}, err
	}
	digest := sha256.Sum256(data)
	return api.ChannelVersion{ChannelId: id, Version: hex.EncodeToString(digest[:])}, nil
}

func (h *Handler) GetSyncState(ctx context.Context, _ api.GetSyncStateRequestObject) (api.GetSyncStateResponseObject, error) {
	snapshot, err := h.Service.SyncSnapshot(ctx)
	if err != nil {
		return nil, err
	}
	state := api.GetSyncState200JSONResponse{
		Lists:       make([]api.ChannelVersion, len(snapshot.Lists)),
		Inventories: make([]api.ChannelVersion, len(snapshot.Inventories)),
		Reminders:   make([]api.ChannelVersion, len(snapshot.Reminders)),
	}
	for i, l := range snapshot.Lists {
		state.Lists[i], err = channelVersion(l.Channel.ChannelID, mapListChannel(l.Channel), mapSlice(l.Items, mapListItem))
		if err != nil {
			return nil, err
		}
	}
	for i, c := range snapshot.Inventories {
		state.Inventories[i], err = channelVersion(c.Channel.ChannelID, mapInventoryChannel(c.Channel), mapSlice(c.Items, mapInventoryItem))
		if err != nil {
			return nil, err
		}
	}
	for i, r := range snapshot.Reminders {
		state.Reminders[i], err = channelVersion(r.Channel.ChannelID, mapRemindChannel(r.Channel), mapSlice(r.Tasks, mapTask))
		if err != nil {
			return nil, err
		}
	}
	return state, nil
}
