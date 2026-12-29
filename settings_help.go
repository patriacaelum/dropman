package main

const (
	settingAPIToken      = "api_token"
	settingRegion        = "region"
	settingDropletName   = "droplet_name"
	settingSize          = "size"
	settingImage         = "image"
	settingSSH           = "ssh_fingerprint"
	settingVolumeID      = "volume_id"
	settingVolumeSize    = "volume_size_gb"
	settingAdminEmail    = "admin_email"
	settingAdminPassword = "admin_password"
	settingIdleMinutes   = "idle_minutes"
	settingCloudInit     = "cloud_init"
)

// SettingsFieldKeys is every Settings row that has an info tooltip.
var SettingsFieldKeys = []string{
	settingAPIToken,
	settingRegion,
	settingDropletName,
	settingSize,
	settingImage,
	settingSSH,
	settingVolumeID,
	settingVolumeSize,
	settingAdminEmail,
	settingAdminPassword,
	settingIdleMinutes,
	settingCloudInit,
}

var settingsTooltips = map[string]string{
	settingAPIToken: "Required for Refresh, Create, Destroy, and region lookup. " +
		"DigitalOcean personal access token, usually starting with dop_v1_. " +
		"Stored locally with owner-only permissions. " +
		"Custom scopes: droplet:create, droplet:read, droplet:delete, " +
		"block_storage:create, block_storage:read, sizes:read, regions:read, " +
		"image:read, snapshot:read, actions:read, vpc:read. " +
		"Add ssh_key:read if SSH fingerprint is set. Full Access also works.",
	settingRegion: "Required for Create. DigitalOcean datacenter slug, such as tor1. " +
		"Options load from the GPU catalog for the size slug, not from live capacity. " +
		"RTX 4000 Ada is currently offered in tor1.",
	settingDropletName: "Required. Name of the GPU Droplet. Default fiction-writer if left empty on save. " +
		"When Volume ID is empty, this name is also used to find or create the volume.",
	settingSize: "Required. DigitalOcean size slug. Default gpu-4000adax1-20gb. " +
		"Changing this reloads the available regions.",
	settingImage: "Required. Image slug or snapshot ID. Default gpu-h100x1-base. " +
		"dropman does not create snapshots.",
	settingSSH: "Optional. Fingerprint of an SSH key already on the DigitalOcean team. " +
		"Leave empty to create the droplet with no SSH key.",
	settingVolumeID: "Optional. If set, attach that existing volume. " +
		"If empty, dropman finds a volume named from the droplet name in the selected region, or creates one. " +
		"Create does not write the new volume ID back into Settings.",
	settingVolumeSize: "Used only when creating a new volume. Default 100 GB. " +
		"Ignored if Volume ID is set or a matching named volume already exists.",
	settingAdminEmail: "Required for Create and Expand. Cloud-init creates the Open WebUI admin with this email. " +
		"Also used to sign in for the model list and Expand.",
	settingAdminPassword: "Required for Create, idle heartbeat, model list, and Expand. " +
		"Also the Open WebUI login password. Heartbeat basic-auth user is dropman.",
	settingIdleMinutes: "Minutes of no Open WebUI activity before the idle-destroy warning. Default 60. " +
		"Idle checks run only while this app is open.",
	settingCloudInit: "Optional override of the droplet boot script. The default template is filled automatically. " +
		"Limit 64 KiB. Keep the volume mount and HTTPS/heartbeat paths if idle detection and Open WebUI should keep working.",
}

func SettingsTooltip(key string) string {
	return settingsTooltips[key]
}
