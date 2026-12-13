package application

import (
	"context"

	"github.com/yone-k/yone-discord-bot/backend/internal/domain"
)

type ReminderSnapshot struct {
	Channel domain.RemindChannelSettings
	Tasks   []domain.RemindTask
}

type SyncSnapshot struct {
	Lists       []domain.List
	Inventories []domain.InventoryCatalog
	Reminders   []ReminderSnapshot
}

func (s *Service) SyncSnapshot(ctx context.Context) (*SyncSnapshot, error) {
	return read(s, ctx, func(r Repository) (*SyncSnapshot, error) {
		snapshot := &SyncSnapshot{}
		lists, err := r.Lists(ctx)
		if err != nil {
			return nil, err
		}
		for _, channel := range lists {
			list, err := getList(ctx, r, channel.ChannelID, false)
			if err != nil {
				return nil, err
			}
			snapshot.Lists = append(snapshot.Lists, *list)
		}
		catalogs, err := r.Catalogs(ctx)
		if err != nil {
			return nil, err
		}
		for _, channel := range catalogs {
			catalog, err := getCatalog(ctx, r, channel.ChannelID, false)
			if err != nil {
				return nil, err
			}
			snapshot.Inventories = append(snapshot.Inventories, *catalog)
		}
		reminders, err := r.RemindChannels(ctx)
		if err != nil {
			return nil, err
		}
		for _, channel := range reminders {
			tasks, err := r.Tasks(ctx, channel.ChannelID, false)
			if err != nil {
				return nil, err
			}
			snapshot.Reminders = append(snapshot.Reminders, ReminderSnapshot{Channel: channel, Tasks: tasks})
		}
		return snapshot, nil
	})
}
