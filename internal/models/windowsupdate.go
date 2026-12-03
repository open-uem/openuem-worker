package models

import (
	"context"

	"github.com/open-uem/ent/agent"
	"github.com/open-uem/ent/windowsupdateinstall"
	"github.com/open-uem/nats"
)

// SaveWindowsUpdateInstallInfo persists the results of a remote Windows Update
// installation. Results are upserted per agent and update so a retried
// installation replaces the previous outcome.
func (m *Model) SaveWindowsUpdateInstallInfo(data *nats.WindowsUpdateInstallReport) error {
	ctx := context.Background()

	for _, result := range data.Results {
		exists, err := m.Client.WindowsUpdateInstall.Query().
			Where(
				windowsupdateinstall.UpdateID(result.UpdateID),
				windowsupdateinstall.HasOwnerWith(agent.ID(data.AgentID)),
			).
			Exist(ctx)
		if err != nil {
			return err
		}

		if exists {
			err := m.Client.WindowsUpdateInstall.Update().
				SetTitle(result.Title).
				SetKB(result.KB).
				SetSuccess(result.Success).
				SetError(result.Error).
				SetRebootRequired(data.RebootRequired).
				SetInstalledAt(data.When).
				Where(
					windowsupdateinstall.UpdateID(result.UpdateID),
					windowsupdateinstall.HasOwnerWith(agent.ID(data.AgentID)),
				).
				Exec(ctx)
			if err != nil {
				return err
			}
		} else {
			err := m.Client.WindowsUpdateInstall.Create().
				SetOwnerID(data.AgentID).
				SetUpdateID(result.UpdateID).
				SetTitle(result.Title).
				SetKB(result.KB).
				SetSuccess(result.Success).
				SetError(result.Error).
				SetRebootRequired(data.RebootRequired).
				SetInstalledAt(data.When).
				Exec(ctx)
			if err != nil {
				return err
			}
		}
	}

	return nil
}
