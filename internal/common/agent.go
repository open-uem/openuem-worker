package common

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/open-uem/ent"
	"github.com/open-uem/ent/agent"
	"github.com/open-uem/ent/task"
	openuem_nats "github.com/open-uem/nats"
	"github.com/open-uem/utils"
	"github.com/open-uem/wingetcfg/wingetcfg"

	ansiblecfg "github.com/open-uem/openuem-ansible-config/ansible"
	"gopkg.in/yaml.v3"
)

func (w *Worker) SubscribeToAgentWorkerQueues() error {
	_, err := w.NATSConnection.QueueSubscribe("report", "openuem-agents", w.ReportReceivedHandler)
	if err != nil {
		log.Printf("[ERROR]: could not subscribe to report NATS message, reason: %v", err)
		return err
	}
	log.Printf("[INFO]: subscribed to message report")

	_, err = w.NATSConnection.QueueSubscribe("deployresult", "openuem-agents", w.DeployResultReceivedHandler)
	if err != nil {
		log.Printf("[ERROR]: could not subscribe to deployresult NATS message, reason: %v", err)
		return err
	}
	log.Printf("[INFO]: subscribed to message deployresult")

	_, err = w.NATSConnection.QueueSubscribe("wuinstallresult", "openuem-agents", w.WUInstallResultReceivedHandler)
	if err != nil {
		log.Printf("[ERROR]: could not subscribe to wuinstallresult NATS message, reason: %v", err)
		return err
	}
	log.Printf("[INFO]: subscribed to message wuinstallresult")

	_, err = w.NATSConnection.QueueSubscribe("ping.agentworker", "openuem-agents", w.PingHandler)
	if err != nil {
		log.Printf("[ERROR]: could not subscribe to ping.agentworker NATS message, reason: %v", err)
		return err
	}
	log.Printf("[INFO]: subscribed to message ping.agentworker")

	_, err = w.NATSConnection.QueueSubscribe("agentconfig", "openuem-agents", w.AgentConfigHandler)
	if err != nil {
		log.Printf("[ERROR]: could not subscribe to agentconfig NATS message, reason: %v", err)
		return err
	}
	log.Printf("[INFO]: subscribed to message agentconfig")

	_, err = w.NATSConnection.QueueSubscribe("wingetcfg.profiles", "openuem-agents", w.ApplyWindowsEndpointProfiles)
	if err != nil {
		log.Printf("[ERROR]: could not subscribe to wingetcfg.profiles NATS message, reason: %v", err)
		return err
	}
	log.Printf("[INFO]: subscribed to message wingetcfg.profiles")

	_, err = w.NATSConnection.QueueSubscribe("ansiblecfg.profiles", "openuem-agents", w.ApplyUnixEndpointProfiles)
	if err != nil {
		log.Printf("[ERROR]: could not subscribe to ansiblecfg.profiles NATS message, reason: %v", err)
		return err
	}
	log.Printf("[INFO]: subscribed to message ansiblecfg.profiles")

	_, err = w.NATSConnection.QueueSubscribe("wingetcfg.deploy", "openuem-agents", w.WinGetCfgDeploymentReport)
	if err != nil {
		log.Printf("[ERROR]: could not subscribe to wingetcfg.deploy NATS message, reason: %v", err)
		return err
	}
	log.Printf("[INFO]: subscribed to message wingetcfg.deploy")

	_, err = w.NATSConnection.QueueSubscribe("wingetcfg.exclude", "openuem-agents", w.WinGetCfgMarkPackageAsExcluded)
	if err != nil {
		log.Printf("[ERROR]: could not subscribe to wingetcfg.exclude NATS message, reason: %v", err)
		return err
	}
	log.Printf("[INFO]: subscribed to message wingetcfg.exclude")

	_, err = w.NATSConnection.QueueSubscribe("wingetcfg.report", "openuem-agents", w.ProfileReportResponseHandler)
	if err != nil {
		log.Printf("[ERROR]: could not subscribe to wingetcfg.report NATS message, reason: %v", err)
		return err
	}
	log.Printf("[INFO]: subscribed to message wingetcfg.report")
	return nil
}

func (w *Worker) ReportReceivedHandler(msg *nats.Msg) {
	data := openuem_nats.AgentReport{}
	tenantID := ""

	if err := json.Unmarshal(msg.Data, &data); err != nil {
		log.Printf("[ERROR]: could not unmarshal agent report, reason: %v\n", err)
	}

	requestConfig := openuem_nats.RemoteConfigRequest{
		AgentID:  data.AgentID,
		TenantID: data.Tenant,
		SiteID:   data.Site,
	}

	autoAdmitAgents := false

	// Check if agent exists
	exists, err := w.Model.Client.Agent.Query().Where(agent.ID(data.AgentID)).Exist(context.Background())
	if err != nil {
		log.Printf("[ERROR]: could not check if agent exists, reason: %v\n", err)
	} else {
		if exists {
			id, err := w.Model.GetTenantFromAgentID(requestConfig)
			if err != nil {
				log.Printf("[ERROR]: could not get tenant ID, reason: %v\n", err)
			} else {
				tenantID = strconv.Itoa(id)
			}
		} else {
			tenantID = data.Tenant
		}

		settings, err := w.Model.GetSettings(tenantID)
		if err != nil {
			log.Printf("[ERROR]: could not get OpenUEM general settings, reason: %v\n", err)
		} else {
			autoAdmitAgents = settings.AutoAdmitAgents
		}
	}

	if err := w.Model.SaveAgentInfo(&data, w.NATSServers, autoAdmitAgents); err != nil {
		log.Printf("[ERROR]: could not save agent info into database, reason: %v\n", err.Error())
	}

	if err := w.Model.SaveComputerInfo(&data); err != nil {
		log.Printf("[ERROR]: could not save computer info into database, reason: %v\n", err)
	}

	if err := w.Model.SaveOSInfo(&data); err != nil {
		log.Printf("[ERROR]: could not save operating system info into database, reason: %v\n", err)
	}

	if err := w.Model.SaveAntivirusInfo(&data); err != nil {
		log.Printf("[ERROR]: could not save antivirus info into database, reason: %v\n", err)
	}

	if err := w.Model.SaveSystemUpdateInfo(&data); err != nil {
		log.Printf("[ERROR]: could not save system updates info into database, reason: %v\n", err)
	}

	if err := w.Model.SaveAppsInfo(&data); err != nil {
		log.Printf("[ERROR]: could not save apps info into database, reason: %v\n", err)
	}

	if err := w.Model.SaveMonitorsInfo(&data); err != nil {
		log.Printf("[ERROR]: could not save monitors info into database, reason: %v\n", err)
	}

	if err := w.Model.SaveMemorySlotsInfo(&data); err != nil {
		log.Printf("[ERROR]: could not save memory slots info into database, reason: %v\n", err)
	}

	if err := w.Model.SaveLogicalDisksInfo(&data); err != nil {
		log.Printf("[ERROR]: could not save logical disks info into database, reason: %v\n", err)
	}

	if err := w.Model.SavePhysicalDisksInfo(&data); err != nil {
		log.Printf("[ERROR]: could not save physical disks info into database, reason: %v\n", err)
	}

	if err := w.Model.SavePrintersInfo(&data); err != nil {
		log.Printf("[ERROR]: could not save printers info into database, reason: %v\n", err)
	}

	if err := w.Model.SaveNetworkAdaptersInfo(&data); err != nil {
		log.Printf("[ERROR]: could not save network adapters info into database, reason: %v\n", err)
	}

	if err := w.Model.SaveSharesInfo(&data); err != nil {
		log.Printf("[ERROR]: could not save shares info into database, reason: %v\n", err)
	}

	if err := w.Model.SaveUpdatesInfo(&data); err != nil {
		log.Printf("[ERROR]: could not save updates info into database, reason: %v\n", err)
	}

	if err := w.Model.SaveReleaseInfo(&data); err != nil {
		log.Printf("[ERROR]: could not save release info into database, reason: %v\n", err)
	}

	if err := w.Model.SaveNetbirdInfo(&data); err != nil {
		log.Printf("[ERROR]: could not save Netbird info into database, reason: %v\n", err)
	}

	if err := msg.Respond([]byte("Report received!")); err != nil {
		log.Printf("[ERROR]: could not respond to report message, reason: %v\n", err)
	}
}

func (w *Worker) DeployResultReceivedHandler(msg *nats.Msg) {
	data := openuem_nats.DeployAction{}

	if err := json.Unmarshal(msg.Data, &data); err != nil {
		log.Printf("[ERROR]: could not unmarshal deploy message, reason: %v\n", err)
	}

	if err := w.Model.SaveDeployInfo(&data); err != nil {
		log.Printf("[ERROR]: could not save deployment info into database, reason: %v\n", err)

		if err := msg.Respond([]byte(err.Error())); err != nil {
			log.Printf("[ERROR]: could not respond to deploy message, reason: %v\n", err)
		}
		return
	}

	if err := msg.Respond([]byte("")); err != nil {
		log.Printf("[ERROR]: could not respond to deploy message, reason: %v\n", err)
	}
}

// WUInstallResultReceivedHandler persists the results of a remote Windows
// Update installation reported by an agent.
func (w *Worker) WUInstallResultReceivedHandler(msg *nats.Msg) {
	data := openuem_nats.WindowsUpdateInstallReport{}

	if err := json.Unmarshal(msg.Data, &data); err != nil {
		log.Printf("[ERROR]: could not unmarshal Windows Update install report, reason: %v\n", err)
		return
	}

	if data.When.IsZero() {
		data.When = time.Now()
	}

	if err := w.Model.SaveWindowsUpdateInstallInfo(&data); err != nil {
		log.Printf("[ERROR]: could not save Windows Update install info into database, reason: %v\n", err)
	}

	log.Printf("[INFO]: Windows Update install report received from agent %s, %d result(s), reboot required: %v", data.AgentID, len(data.Results), data.RebootRequired)
}

func (w *Worker) ApplyWindowsEndpointProfiles(msg *nats.Msg) {
	configurations := []openuem_nats.ProfileConfig{}
	profileRequest := openuem_nats.CfgProfiles{}

	// log.Println("[DEBUG]: received a wingetcfg.profiles message")

	// Unmarshal data and get agentID
	if err := json.Unmarshal(msg.Data, &profileRequest); err != nil {
		log.Println("[ERROR]: could not unmarshall profile request", err.Error())
		if err := msg.Respond(nil); err != nil {
			log.Printf("[ERROR]: could not send response to the agent requesting a profile, reason: %v\n", err)
		}
		return
	}

	// Check agentID
	if profileRequest.AgentID == "" {
		log.Println("[ERROR]: agentID must not be empty")
		if err := msg.Respond(nil); err != nil {
			log.Printf("[ERROR]: could not send response to the agent requesting a profile, reason: %v\n", err)
		}
		return
	}

	// log.Println("[DEBUG]: received a wingetcfg.profiles message for: ", profileRequest.AgentID)

	// Get profiles that should apply to this agent
	profiles, err := w.GetAppliedProfiles(profileRequest)
	if err != nil {
		log.Printf("[ERROR]: could not get applied profiles, reason: %v", err)
		if err := msg.Respond(nil); err != nil {
			log.Printf("[ERROR]: could not send response to the agent requesting a profile, reason: %v\n", err)
		}
		return
	}

	// Now inform which packages has been excluded to the agent
	exclusions, err := w.Model.GetExcludedWinGetPackages(profileRequest.AgentID)
	if err != nil {
		log.Printf("[ERROR]: could not get WinGetCfg packages exclusions, reason: %v", err)
		if err := msg.Respond(nil); err != nil {
			log.Printf("[ERROR]: could not send response to the agent requesting a profile, reason: %v\n", err)
		}
		return
	}

	deployments, err := w.Model.GetDeployedPackages(profileRequest.AgentID)
	if err != nil {
		log.Printf("[ERROR]: could not get deployed packages with WinGet, reason: %v", err)
		if err := msg.Respond(nil); err != nil {
			log.Printf("[ERROR]: could not send response to the agent requesting a profile, reason: %v\n", err)
		}
		return
	}

	// Generate config for each profile to be applied
	for _, profile := range profiles {
		p := openuem_nats.ProfileConfig{
			ProfileID:   profile.ID,
			Exclusions:  exclusions,
			Deployments: deployments,
		}

		// Generate WinGet config
		p.WinGetConfig, err = w.GenerateWinGetConfig(profile)
		if err != nil {
			log.Printf("[ERROR]: could not generate config for profile: %s, reason: %v", profile.Name, err)
			continue
		}

		// Generate NetBird config
		netbirdConfig, err := w.GenerateNetbirdConfig(profile, profileRequest.AgentID)
		if err != nil {
			log.Printf("[ERROR]: could not generate netbird config for profile: %s, reason: %v", profile.Name, err)
			continue
		}
		p.NetBirdConfig = netbirdConfig

		configurations = append(configurations, p)
	}

	// Send response
	data, err := yaml.Marshal(configurations)
	if err != nil {
		log.Printf("[ERROR]: could not marshal configurations, reason: %v", err)
	}

	// log.Println("[DEBUG]: going to respond wingetcfg.profiles message for: ", profileRequest.AgentID)

	if err := msg.Respond(data); err != nil {
		log.Printf("[ERROR]: could not send wingetcfg message with profiles to the agent, reason: %v\n", err)
	}

	// log.Println("[DEBUG]: should have responded to wingetcfg.profiles message for: ", profileRequest.AgentID)
}

func (w *Worker) ApplyUnixEndpointProfiles(msg *nats.Msg) {
	configurations := []openuem_nats.ProfileConfig{}
	profileRequest := openuem_nats.CfgProfiles{}

	// Unmarshal data and get agentID
	if err := json.Unmarshal(msg.Data, &profileRequest); err != nil {
		log.Println("[ERROR]: could not unmarshall profile request")
		if err := msg.Respond(nil); err != nil {
			log.Printf("[ERROR]: could not send response to the agent requesting a profile, reason: %v\n", err)
		}
		return
	}

	// Check agentID
	if profileRequest.AgentID == "" {
		log.Println("[ERROR]: agentID must not be empty")
		if err := msg.Respond(nil); err != nil {
			log.Printf("[ERROR]: could not send response to the agent requesting a profile, reason: %v\n", err)
		}
		return
	}

	// Get profiles that should apply to this agent
	profiles, err := w.GetAppliedProfiles(profileRequest)
	if err != nil {
		log.Printf("[ERROR]: could not get applied profiles, reason: %v", err)
		if err := msg.Respond(nil); err != nil {
			log.Printf("[ERROR]: could not send response to the agent requesting a profile, reason: %v\n", err)
		}
		return
	}

	// Generate config for each profile to be applied
	for _, profile := range profiles {
		p := openuem_nats.ProfileConfig{
			ProfileID:     profile.ID,
			AnsibleConfig: []*ansiblecfg.AnsiblePlaybook{},
		}

		// Generate Ansible config
		ansibleConfig, err := w.GenerateAnsibleConfig(profile, profileRequest.AgentID)
		if err != nil {
			log.Printf("[ERROR]: could not generate ansible config for profile: %s, reason: %v", profile.Name, err)
			continue
		}

		if len(ansibleConfig.Tasks) > 0 {
			p.AnsibleConfig = append(p.AnsibleConfig, ansibleConfig)
		}

		// Generate NetBird config
		netbirdConfig, err := w.GenerateNetbirdConfig(profile, profileRequest.AgentID)
		if err != nil {
			log.Printf("[ERROR]: could not generate netbird config for profile: %s, reason: %v", profile.Name, err)
			continue
		}
		p.NetBirdConfig = netbirdConfig

		configurations = append(configurations, p)
	}

	// Send response
	data, err := yaml.Marshal(configurations)
	if err != nil {
		log.Printf("[ERROR]: could not marshal configurations, reason: %v", err)
	}

	if err := msg.Respond(data); err != nil {
		log.Printf("[ERROR]: could not send wingetcfg message with profiles to the agent, reason: %v\n", err)
	}
}

func (w *Worker) GetAppliedProfiles(cfg openuem_nats.CfgProfiles) ([]*ent.Profile, error) {

	a, err := w.Model.Client.Agent.Query().WithSite(func(q *ent.SiteQuery) { q.WithTenant().All(context.Background()) }).Where(agent.ID(cfg.AgentID)).Only(context.Background())
	if err != nil {
		return nil, err
	}

	sites := a.Edges.Site
	if len(sites) != 1 {
		return nil, fmt.Errorf("agent should be associated with only one site")
	}

	tenant := a.Edges.Site[0].Edges.Tenant
	if tenant == nil {
		return nil, fmt.Errorf("agent should be associated with one tenant")
	}

	if cfg.ProfileID == 0 {

		profilesAppliedToAll, err := w.Model.GetProfilesAppliedToAll(sites[0].ID, tenant.ID)
		if err != nil {
			return nil, err
		}

		profilesAppliedToAgent, err := w.Model.GetProfilesAppliedToAgent(sites[0].ID, cfg.AgentID, tenant.ID)
		if err != nil {
			return nil, err
		}

		return append(profilesAppliedToAll, profilesAppliedToAgent...), nil
	} else {
		profilesAppliedToAll, err := w.Model.GetProfilesAppliedToAllFilteredByProfile(sites[0].ID, cfg.ProfileID)
		if err != nil {
			return nil, err
		}

		profilesAppliedToAgent, err := w.Model.GetProfilesAppliedToAgentFilteredByProfile(sites[0].ID, cfg.AgentID, cfg.ProfileID)
		if err != nil {
			return nil, err
		}

		return append(profilesAppliedToAll, profilesAppliedToAgent...), nil
	}
}

func (w *Worker) GenerateWinGetConfig(profile *ent.Profile) (*wingetcfg.WinGetCfg, error) {
	if len(profile.Edges.Tasks) == 0 {
		return nil, nil
	}

	cfg := wingetcfg.NewWingetCfg()

	idCmp := func(a, b *ent.Task) int {
		return cmp.Compare(a.Order, b.Order)
	}

	slices.SortFunc(profile.Edges.Tasks, idCmp)

	for _, t := range profile.Edges.Tasks {
		// ignore any tasks
		if t.AgentType == task.AgentTypeAny {
			continue
		}

		// ignore disabled tasks
		if t.Disabled {
			continue
		}

		taskID := fmt.Sprintf("task_%d_%d", t.ID, t.Version)

		switch t.Type {
		case task.TypeWingetInstall:
			installPackage, err := wingetcfg.InstallPackage(taskID, t.PackageName, t.PackageID, "winget", t.PackageVersion, t.PackageLatest)
			if err != nil {
				return nil, err
			}
			cfg.AddResource(installPackage)
		case task.TypeWingetDelete:
			uninstallPackage, err := wingetcfg.UninstallPackage(taskID, t.PackageName, t.PackageID, "winget", t.PackageVersion, t.PackageLatest)
			if err != nil {
				return nil, err
			}
			cfg.AddResource(uninstallPackage)
		case task.TypeAddRegistryKey:
			registryKey, err := wingetcfg.AddRegistryKey(taskID, t.Name, t.RegistryKey)
			if err != nil {
				return nil, err
			}
			cfg.AddResource(registryKey)
		case task.TypeRemoveRegistryKey:
			registryKey, err := wingetcfg.RemoveRegistryKey(taskID, t.Name, t.RegistryKey, t.RegistryForce)
			if err != nil {
				return nil, err
			}
			cfg.AddResource(registryKey)
		case task.TypeUpdateRegistryKeyDefaultValue:
			registryKey, err := wingetcfg.UpdateRegistryKeyDefaultValue(taskID, t.Name, t.RegistryKey, string(t.RegistryKeyValueType), t.RegistryKeyValueData, t.RegistryForce)
			if err != nil {
				return nil, err
			}
			cfg.AddResource(registryKey)
		case task.TypeAddRegistryKeyValue:
			registryKey, err := wingetcfg.AddRegistryValue(taskID, t.Name, t.RegistryKey, t.RegistryKeyValueName, string(t.RegistryKeyValueType), t.RegistryKeyValueData, t.RegistryHex, t.RegistryForce)
			if err != nil {
				return nil, err
			}
			cfg.AddResource(registryKey)
		case task.TypeRemoveRegistryKeyValue:
			registryKey, err := wingetcfg.RemoveRegistryValue(taskID, t.Name, t.RegistryKey, t.RegistryKeyValueName)
			if err != nil {
				return nil, err
			}
			cfg.AddResource(registryKey)
		case task.TypeAddLocalUser:
			// decrypt local user password if key is set
			if w.EncryptionMasterKey != "" {
				isPasswordEncrypted, err := utils.IsSensitiveFieldEncrypted(t.LocalUserPassword, w.EncryptionMasterKey)
				if err != nil {
					return nil, err
				}

				if isPasswordEncrypted {
					t.LocalUserPassword, err = utils.DecryptSensitiveField(t.LocalUserPassword, w.EncryptionMasterKey)
					return nil, err
				}
			}

			localUser, err := wingetcfg.AddOrModifyLocalUser(taskID, t.LocalUserUsername, t.LocalUserDescription, t.LocalUserDisable, t.LocalUserFullname, t.LocalUserPassword, t.LocalUserPasswordChangeNotAllowed, t.LocalUserPasswordChangeRequired, t.LocalUserPasswordNeverExpires)
			if err != nil {
				return nil, err
			}
			cfg.AddResource(localUser)
		case task.TypeRemoveLocalUser:
			localUser, err := wingetcfg.RemoveLocalUser(taskID, t.LocalUserUsername)
			if err != nil {
				return nil, err
			}
			cfg.AddResource(localUser)
		case task.TypeAddLocalGroup:
			localGroup, err := wingetcfg.AddOrModifyLocalGroup(taskID, t.LocalGroupName, t.LocalGroupDescription, t.LocalGroupMembers)
			if err != nil {
				return nil, err
			}
			cfg.AddResource(localGroup)
		case task.TypeRemoveLocalGroup:
			localGroup, err := wingetcfg.RemoveLocalGroup(taskID, t.LocalGroupName)
			if err != nil {
				return nil, err
			}
			cfg.AddResource(localGroup)
		case task.TypeAddUsersToLocalGroup:
			localGroup, err := wingetcfg.IncludeMembersToGroup(taskID, t.LocalGroupName, t.LocalGroupMembersToInclude)
			if err != nil {
				return nil, err
			}
			cfg.AddResource(localGroup)
		case task.TypeRemoveUsersFromLocalGroup:
			localGroup, err := wingetcfg.ExcludeMembersFromGroup(taskID, t.LocalGroupName, t.LocalGroupMembersToExclude)
			if err != nil {
				return nil, err
			}
			cfg.AddResource(localGroup)
		case task.TypeMsiInstall:
			msiInstall, err := wingetcfg.InstallMSIPackage(taskID, fmt.Sprintf("Install %s", t.MsiProductid), t.MsiProductid, t.MsiPath, t.MsiArguments, t.MsiLogPath, t.MsiFileHash, string(t.MsiFileHashAlg))
			if err != nil {
				return nil, err
			}
			cfg.AddResource(msiInstall)
		case task.TypeMsiUninstall:
			msiUninstall, err := wingetcfg.UninstallMSIPackage(taskID, fmt.Sprintf("Uninstall %s", t.MsiProductid), t.MsiProductid, t.MsiPath, t.MsiArguments, t.MsiLogPath, t.MsiFileHash, string(t.MsiFileHashAlg))
			if err != nil {
				return nil, err
			}
			cfg.AddResource(msiUninstall)
		case task.TypePowershellScript:
			msiUninstall, err := wingetcfg.ExecutePowershellScript(taskID, t.Name, t.Script, t.ScriptRun.String())
			if err != nil {
				return nil, err
			}
			cfg.AddResource(msiUninstall)
		}
	}
	return cfg, nil
}

func (w *Worker) GenerateAnsibleConfig(profile *ent.Profile, agentID string) (*ansiblecfg.AnsiblePlaybook, error) {
	var err error

	if len(profile.Edges.Tasks) == 0 {
		return nil, nil
	}

	a, err := w.Model.Client.Agent.Get(context.Background(), agentID)
	if err != nil {
		return nil, err
	}

	pb := ansiblecfg.NewAnsiblePlaybook()
	pb.Name = profile.Name

	idCmp := func(a, b *ent.Task) int {
		return cmp.Compare(a.Order, b.Order)
	}

	slices.SortFunc(profile.Edges.Tasks, idCmp)

	for _, t := range profile.Edges.Tasks {

		// ignore tasks not suitable for this agent os
		if t.AgentType == task.AgentTypeAny {
			continue
		}

		if a.Os == "macos" || a.Os == "macOS" {
			if t.AgentType == task.AgentTypeLinux {
				continue
			}
		} else {
			if t.AgentType == task.AgentTypeMacos {
				continue
			}
		}

		// ignore disabled tasks
		if t.Disabled {
			continue
		}

		switch t.Type {
		case task.TypeAddUnixLocalGroup:
			var gid int

			if t.LocalGroupID != "" {
				gid, err = strconv.Atoi(t.LocalGroupID)
				if err != nil {
					return nil, err
				}
			}

			addLocalGroup, err := ansiblecfg.AddLocalGroup(fmt.Sprintf("task_%d", t.ID), t.LocalGroupName, gid, t.LocalGroupSystem, t.IgnoreErrors)
			if err != nil {
				return nil, err
			}
			pb.AddAnsibleTask(addLocalGroup)

		case task.TypeAddUnixLocalUser:
			var expires float64
			var password_expire_account_disable int
			var password_expire_max int
			var password_expire_min int
			var password_expire_warn int
			var ssh_key_bits int
			var uid int
			var uid_max int
			var uid_min int

			if t.LocalUserExpires != "" {
				expires, err = strconv.ParseFloat(t.LocalUserExpires, 64)
				if err != nil {
					return nil, err
				}
			}

			if t.LocalUserPasswordExpireAccountDisable != "" {
				password_expire_account_disable, err = strconv.Atoi(t.LocalUserPasswordExpireAccountDisable)
				if err != nil {
					return nil, err
				}
			}

			if t.LocalUserPasswordExpireMax != "" {
				password_expire_max, err = strconv.Atoi(t.LocalUserPasswordExpireMax)
				if err != nil {
					return nil, err
				}
			}

			if t.LocalUserPasswordExpireMin != "" {
				password_expire_min, err = strconv.Atoi(t.LocalUserPasswordExpireMin)
				if err != nil {
					return nil, err
				}
			}

			if t.LocalUserPasswordExpireWarn != "" {
				password_expire_warn, err = strconv.Atoi(t.LocalUserPasswordExpireWarn)
				if err != nil {
					return nil, err
				}
			}

			if t.LocalUserSSHKeyBits != "" {
				ssh_key_bits, err = strconv.Atoi(t.LocalUserSSHKeyBits)
				if err != nil {
					return nil, err
				}
			}

			if t.LocalUserID != "" {
				uid, err = strconv.Atoi(t.LocalUserID)
				if err != nil {
					return nil, err
				}
			}

			if t.LocalUserIDMax != "" {
				uid_max, err = strconv.Atoi(t.LocalUserIDMax)
				if err != nil {
					return nil, err
				}
			}

			if t.LocalUserIDMin != "" {
				uid_min, err = strconv.Atoi(t.LocalUserIDMin)
				if err != nil {
					return nil, err
				}
			}

			// decrypt local user password if key is set
			if w.EncryptionMasterKey != "" {
				isAccessTokenEncrypted, err := utils.IsSensitiveFieldEncrypted(t.LocalUserPassword, w.EncryptionMasterKey)
				if err != nil {
					return nil, err
				}

				if isAccessTokenEncrypted {
					t.LocalUserPassword, err = utils.DecryptSensitiveField(t.LocalUserPassword, w.EncryptionMasterKey)
					return nil, err
				}
			}

			addLinuxUser, err := ansiblecfg.AddLocalUser(fmt.Sprintf("task_%d", t.ID), t.LocalUserAppend, t.LocalUserDescription,
				t.LocalUserCreateHome, expires, t.LocalUserForce, t.LocalUserGenerateSSHKey, t.LocalUserGroup, t.LocalUserGroups,
				t.LocalUserHome, t.LocalUserUsername, t.LocalUserNonunique, t.LocalUserPassword, password_expire_account_disable, password_expire_max,
				password_expire_min, password_expire_warn, t.LocalUserPasswordLock, t.LocalUserShell, t.LocalUserSkeleton, ssh_key_bits,
				t.LocalUserSSHKeyComment, t.LocalUserSSHKeyFile, t.LocalUserSSHKeyPassphrase, t.LocalUserSSHKeyType,
				t.LocalUserSystem, t.LocalUserUmask, uid, uid_max, uid_min, t.AgentType.String(), t.IgnoreErrors)

			if err != nil {
				return nil, err
			}
			pb.AddAnsibleTask(addLinuxUser)

		case task.TypeRemoveLocalUser:
			removeLinux, err := ansiblecfg.RemoveLocalUser(fmt.Sprintf("task_%d", t.ID), t.LocalUserForce, t.LocalUserUsername, t.IgnoreErrors)
			if err != nil {
				return nil, err
			}
			pb.AddAnsibleTask(removeLinux)

		case task.TypeRemoveUnixLocalGroup:
			removeLocalGroup, err := ansiblecfg.RemoveLocalGroup(fmt.Sprintf("task_%d", t.ID), t.LocalGroupName, t.LocalGroupForce, t.IgnoreErrors)
			if err != nil {
				return nil, err
			}
			pb.AddAnsibleTask(removeLocalGroup)

		case task.TypeUnixScript:
			executeScript, err := ansiblecfg.ExecuteScript(fmt.Sprintf("task_%d", t.ID), t.Script, t.ScriptExecutable, t.ScriptCreates, t.AgentType.String(), t.IgnoreErrors)
			if err != nil {
				return nil, err
			}
			pb.AddAnsibleTask(executeScript)
		case task.TypeFlatpakInstall:
			install, err := ansiblecfg.InstallFlatpakPackage(fmt.Sprintf("task_%d", t.ID), t.PackageID, t.PackageBranch, t.PackageLatest, t.IgnoreErrors)
			if err != nil {
				return nil, err
			}
			pb.AddAnsibleTask(install)
		case task.TypeFlatpakUninstall:
			uninstall, err := ansiblecfg.UninstallFlatpakPackage(fmt.Sprintf("task_%d", t.ID), t.PackageID, t.PackageBranch, t.IgnoreErrors)
			if err != nil {
				return nil, err
			}
			pb.AddAnsibleTask(uninstall)
		case task.TypeBrewFormulaInstall:
			install, err := ansiblecfg.InstallHomeBrewFormula(fmt.Sprintf("task_%d", t.ID), t.PackageID, t.BrewInstallOptions, t.BrewUpdate, t.IgnoreErrors)
			if err != nil {
				return nil, err
			}
			pb.AddAnsibleTask(install)
		case task.TypeBrewFormulaUpgrade:
			upgrade, err := ansiblecfg.UpgradeHomeBrewFormula(fmt.Sprintf("task_%d", t.ID), t.PackageID, t.BrewUpdate, t.BrewUpgradeAll, t.BrewUpgradeOptions, t.IgnoreErrors)
			if err != nil {
				return nil, err
			}
			pb.AddAnsibleTask(upgrade)
		case task.TypeBrewFormulaUninstall:
			uninstall, err := ansiblecfg.UninstallHomeBrewFormula(fmt.Sprintf("task_%d", t.ID), t.PackageID, t.IgnoreErrors)
			if err != nil {
				return nil, err
			}
			pb.AddAnsibleTask(uninstall)
		case task.TypeBrewCaskInstall:
			install, err := ansiblecfg.InstallHomeBrewCask(fmt.Sprintf("task_%d", t.ID), t.PackageID, t.BrewInstallOptions, t.BrewUpdate, t.IgnoreErrors)
			if err != nil {
				return nil, err
			}
			pb.AddAnsibleTask(install)
		case task.TypeBrewCaskUpgrade:
			upgrade, err := ansiblecfg.UpgradeHomeBrewCask(fmt.Sprintf("task_%d", t.ID), t.PackageID, t.BrewGreedy, t.BrewUpdate, t.BrewUpgradeAll, t.IgnoreErrors)
			if err != nil {
				return nil, err
			}
			pb.AddAnsibleTask(upgrade)
		case task.TypeBrewCaskUninstall:
			uninstall, err := ansiblecfg.UninstallHomeBrewCask(fmt.Sprintf("task_%d", t.ID), t.PackageID, t.IgnoreErrors)
			if err != nil {
				return nil, err
			}
			pb.AddAnsibleTask(uninstall)
		}
	}
	return pb, nil
}

func (w *Worker) GenerateNetbirdConfig(profile *ent.Profile, agentID string) ([]*openuem_nats.NetbirdTask, error) {
	if len(profile.Edges.Tasks) == 0 {
		return []*openuem_nats.NetbirdTask{}, nil
	}

	a, err := w.Model.Client.Agent.Query().WithNetbird().Where(agent.ID(agentID)).Only(context.Background())
	if err != nil {
		return nil, err
	}

	tasks := []*openuem_nats.NetbirdTask{}

	idCmp := func(a, b *ent.Task) int {
		return cmp.Compare(a.Order, b.Order)
	}

	slices.SortFunc(profile.Edges.Tasks, idCmp)

	for _, t := range profile.Edges.Tasks {
		// ignore disabled tasks
		if t.Disabled {
			continue
		}

		nt := openuem_nats.NetbirdTask{}
		nt.ID = strconv.Itoa(t.ID)
		switch t.Type {
		case task.TypeNetbirdInstall:
			if a.Edges.Netbird == nil || (a.Edges.Netbird != nil && !a.Edges.Netbird.Installed) {
				nt.Install = true
				tasks = append(tasks, &nt)
			}
		case task.TypeNetbirdUninstall:
			if a.Edges.Netbird == nil || (a.Edges.Netbird != nil && a.Edges.Netbird.Installed) {
				nt.Uninstall = true
				tasks = append(tasks, &nt)
			}
		case task.TypeNetbirdRegister:
			ns, err := w.Model.GetNetbirdSettings(t.Tenant)
			if err != nil {
				return nil, err
			}

			// decrypt NetBird Access token if key is set
			if w.EncryptionMasterKey != "" {
				isAccessTokenEncrypted, err := utils.IsSensitiveFieldEncrypted(ns.AccessToken, w.EncryptionMasterKey)
				if err != nil {
					return nil, err
				}

				if isAccessTokenEncrypted {
					ns.AccessToken, err = utils.DecryptSensitiveField(ns.AccessToken, w.EncryptionMasterKey)
					return nil, err
				}
			}

			// check if a netbird peer with this name exists
			exists, err := utils.NetBirdPeerExists(strings.ToLower(a.Hostname), ns.ManagementURL, ns.AccessToken)
			if err != nil {
				return nil, err
			}

			// Peer not exists, so let's create a one-off key
			if !exists {
				nt.Register = true
				nt.RegisterInfo = openuem_nats.NetbirdSettings{}

				_, key, err := utils.CreateNetBirdOneOffSetupKeyAPI(ns.ManagementURL, agentID, t.NetbirdGroups, t.NetbirdAllowExtraDNSLabels, ns.AccessToken)
				if err != nil {
					return nil, err
				}

				nt.RegisterInfo.ManagementURL = ns.ManagementURL
				nt.RegisterInfo.OneOffKey = key
				tasks = append(tasks, &nt)
			}
		}
	}

	return tasks, nil
}

func (w *Worker) WinGetCfgDeploymentReport(msg *nats.Msg) {
	deploy := openuem_nats.DeployAction{}

	// log.Println("[DEBUG]: received a wingetcfg.deploy message")

	// Unmarshal data and get agentID
	if err := json.Unmarshal(msg.Data, &deploy); err != nil {
		log.Println("[ERROR]: could not unmarshall WinGetCfg deployment action report from agent")
	}

	// log.Printf("[DEBUG]: deplou info: %v", deploy)

	if err := w.Model.SaveWinGetDeployInfo(deploy); err != nil {
		log.Printf("[ERROR]: could not save WinGetCfg deployment action report from agent, reason: %v", err)
	}

	if err := msg.Respond(nil); err != nil {
		log.Printf("[ERROR]: could not respond to WinGetCfg deployment action report, reason: %v\n", err)
	}

	// log.Println("[DEBUG]: should have responded to wingetcfg.deploy message")
}

func (w *Worker) WinGetCfgMarkPackageAsExcluded(msg *nats.Msg) {
	deploy := openuem_nats.DeployAction{}

	// log.Println("[DEBUG]: received a wingetcfg.deploy message")

	if err := json.Unmarshal(msg.Data, &deploy); err != nil {
		log.Println("[ERROR]: could not unmarshall WinGetCfg deployment action report from agent")
	}

	if err := w.Model.MarkPackageAsExcluded(deploy); err != nil {
		log.Printf("[ERROR]: could not mark package as excluded, reason: %v", err)
	}

	if err := msg.Respond(nil); err != nil {
		log.Printf("[ERROR]: could not respond to WinGetCfg deployment action report, reason: %v\n", err)
	}

	// log.Println("[DEBUG]: should have responded to wingetcfg.deploy message")
}

func (w *Worker) ProfileReportResponseHandler(msg *nats.Msg) {
	report := openuem_nats.ProfileReport{}

	// log.Println("[DEBUG]: received a wingetcfg.report message")

	// Unmarshal data
	if err := json.Unmarshal(msg.Data, &report); err != nil {
		log.Println("[ERROR]: could not unmarshall Profile report from agent")
	}

	// log.Printf("[DEBUG]: wingetcfg.report data, %v", report)

	if err := w.Model.SaveProfileApplicationIssues(report); err != nil {
		log.Printf("[ERROR]: could not save Profile report, reason: %v", err)
	}

	if err := msg.Respond(nil); err != nil {
		log.Printf("[ERROR]: could not respond to Profile report, reason: %v\n", err)
	}

	// log.Println("[DEBUG]: should have responded to wingetcfg.report message")
}
