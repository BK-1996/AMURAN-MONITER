package protocol

import "encoding/json"

// FeatureUIDs matching Veyon's feature registry (https://github.com/veyon/veyon)
// plus AMURAN Monitor lifecycle & network-mode extensions.
const (
	CurrentAppVersion    = "3.1.0"
	MinCompatibleVersion = "2.1.0"

	FeatureMonitoringMode            = "edad8259-b4ef-4ca5-90e6-f238d0fda694"
	FeatureRemoteView                = "a18e545b-1321-4d4e-ac34-adc421c6e9c8"
	FeatureRemoteControl             = "ca00ad68-1709-4abe-85e2-48dff6ccf8a2"
	FeatureScreenLock                = "ccb535a2-1d24-4cc1-a709-8b47d2b2ac79"
	FeatureTextMessage               = "e75ae9c8-ac17-4d00-8f0d-019348346208"
	FeatureDemo                      = "6f4cd922-b63e-40bf-9451-536065c7cdf9"
	FeatureShareOwnScreenFullScreen  = "07b375e1-8ab6-4b48-bcb7-75fb3d56035b"
	FeatureShareOwnScreenWindow      = "68c55fb9-127e-4c9f-9c90-28b998bf1a47"
	FeatureShareUserScreenFullScreen = "b4e542e2-1deb-48ac-910a-bbf8ac9a0bde"
	FeatureShareUserScreenWindow     = "ebfc5ec4-f725-4bfc-a93a-c6d4864c6806"
	FeatureDistributeFiles           = "4a70bd5a-fab2-4a4b-a92a-a1e81d2b75ed"
	FeatureFileCollect               = "5a14c971-e93c-457f-97a0-0b8f1058a58e"
	FeatureStartApp                  = "da9ca56a-b2ad-4fff-8f8a-929b2927b442"
	FeatureOpenWebsite               = "8a11a75d-b3db-48b6-b9cb-f8422ddd5b0c"
	FeaturePowerOn                   = "f483c659-b5e7-4dbc-bd91-2c9403e70ebd"
	FeaturePowerDown                 = "6f5a27a0-0e2f-496e-afcc-7aae62eede10"
	FeaturePowerDownConfirmed        = "ea2406be-d5c7-42b8-9f04-53469d3cc34c"
	FeaturePowerDownDelayed          = "352de795-7fc4-4850-bc57-525bcb7033f5"
	FeaturePowerDownNow              = "a88039f2-6716-40d8-b4e1-9f5cd48e91ed"
	FeatureReboot                    = "4f7d98f0-395a-4fff-b968-e49b8d0f748c"
	FeatureUserLogin                 = "7310707d-3918-460d-a949-65bd152cb958"
	FeatureUserLogoff                = "7311d43d-ab53-439e-a03a-8cb25f7ed526"
	FeatureScreenshot                = "d5ee3aac-2a87-4d05-b827-0c20344490bd"
	FeatureIdentifyUser              = "7310707d-3918-460d-a949-b060bcc4074e"
	FeatureQueryActiveFeatures       = "a0a96fba-425d-414a-aaf4-352b76d7c4f3"
	FeatureQueryApplicationVersion   = "58f5d5d5-9929-48f4-a995-f221c150ae26"

	// AMURAN Monitor extensions
	FeatureStopAgent         = "c8e12a90-4a11-4f5c-b9e2-119988776601"
	FeatureSwitchNetworkMode = "c8e12a90-4a11-4f5c-b9e2-119988776602"
	FeatureApprovePermission = "c8e12a90-4a11-4f5c-b9e2-119988776603"
	FeatureUnpairMaster      = "c8e12a90-4a11-4f5c-b9e2-119988776604"
)

type Envelope struct {
	Type      string          `json:"type"`
	From      string          `json:"from,omitempty"`
	To        string          `json:"to,omitempty"`
	Room      string          `json:"room,omitempty"`
	RequestID string          `json:"request_id,omitempty"`
	Payload   json.RawMessage `json:"payload,omitempty"`
}

type ActiveMasterInfo struct {
	MasterID    string `json:"master_id"`
	KeyName     string `json:"key_name"`
	Role        string `json:"role"`
	Fingerprint string `json:"fingerprint"`
}

type AgentInfo struct {
	ID              string             `json:"id"`
	Hostname        string             `json:"hostname"`
	Username        string             `json:"username"`
	OS              string             `json:"os"`
	Arch            string             `json:"arch"`
	LocalIP         string             `json:"local_ip"`
	TailscaleIP     string             `json:"tailscale_ip,omitempty"`
	MAC             string             `json:"mac,omitempty"`
	KeyName         string             `json:"key_name"`
	KeyFingerprint     string             `json:"key_fingerprint"`
	AppVersion         string             `json:"app_version,omitempty"`
	Location           string             `json:"location"`
	ConnectionMode  string             `json:"connection_mode"`
	NetworkMode     string             `json:"network_mode,omitempty"` // "auto" | "lan_only"
	ScreenWidth     int                `json:"screen_width"`
	ScreenHeight    int                `json:"screen_height"`
	Locked          bool               `json:"locked"`
	DemoActive      bool               `json:"demo_active"`
	E2EEActive         bool               `json:"e2ee_active"`
	ReadOnly           bool               `json:"read_only,omitempty"`
	StartupEnabled     bool               `json:"startup_enabled,omitempty"`
	InstallRole        string             `json:"install_role,omitempty"`
	MonitoringPaused   bool               `json:"monitoring_paused,omitempty"`
	ContinuousMonitor  bool               `json:"continuous_monitor,omitempty"`
	AllowRemoteControl bool               `json:"allow_remote_control,omitempty"`
	AuthorizedCount    int                `json:"authorized_count"`
	ActiveMasters   []ActiveMasterInfo `json:"active_masters,omitempty"`
	Online          bool               `json:"online"`
	LastSeen        string             `json:"last_seen"`
}

type AuthChallenge struct {
	ChallengeID  string `json:"challenge_id"`
	KeyName      string `json:"key_name"`
	Challenge    string `json:"challenge"`
	AgentECDHPub string `json:"agent_ecdh_pub"`
}

type AuthResponse struct {
	ChallengeID   string `json:"challenge_id"`
	KeyName       string `json:"key_name"`
	Fingerprint   string `json:"fingerprint"`
	MasterECDHPub string `json:"master_ecdh_pub"`
	Signature     string `json:"signature"`
}

type AuthResult struct {
	ChallengeID string `json:"challenge_id,omitempty"`
	OK          bool   `json:"ok"`
	Role        string `json:"role,omitempty"`
	SessionID   string `json:"session_id,omitempty"`
	Message     string `json:"message,omitempty"`
}

type EncryptedPacket struct {
	SessionID     string `json:"session_id"`
	Seq           uint64 `json:"seq"`
	InnerType     string `json:"inner_type"`
	CiphertextB64 string `json:"ciphertext_b64"`
}

type FeatureCommand struct {
	FeatureUID string                 `json:"feature_uid"`
	Action     string                 `json:"action"`
	Arguments  map[string]interface{} `json:"arguments,omitempty"`
}

type PermissionRequest struct {
	RequestID string `json:"request_id"`
	AgentID   string `json:"agent_id"`
	Hostname  string `json:"hostname"`
	Username  string `json:"username"`
	Action    string `json:"action"` // "uninstall" | "stop_agent"
	Reason    string `json:"reason,omitempty"`
	Timestamp string `json:"timestamp"`
}

type PermissionDecision struct {
	RequestID string `json:"request_id"`
	Approved  bool   `json:"approved"`
	Reason    string `json:"reason,omitempty"`
}

type ScreenFrame struct {
	AgentID   string `json:"agent_id"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Format    string `json:"format"`
	DataB64   string `json:"data_b64"`
	Timestamp int64  `json:"timestamp"`
}

type DemoFrame struct {
	Mode      string `json:"mode"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	DataB64   string `json:"data_b64"`
	Timestamp int64  `json:"timestamp"`
}

type CollectedFile struct {
	AgentID  string `json:"agent_id"`
	Filename string `json:"filename"`
	DataB64  string `json:"data_b64"`
	Size     int    `json:"size"`
	Error    string `json:"error,omitempty"`
}

type InputEvent struct {
	Kind    string  `json:"kind"`
	X       float64 `json:"x,omitempty"`
	Y       float64 `json:"y,omitempty"`
	Button  string  `json:"button,omitempty"`
	Delta   int     `json:"delta,omitempty"`
	KeyCode int     `json:"key_code,omitempty"`
	Key     string  `json:"key,omitempty"`
	Text    string  `json:"text,omitempty"`
	Combo   []int   `json:"combo,omitempty"`
}

type DiscoveryBeacon struct {
	Product     string `json:"product"`
	AgentID     string `json:"agent_id"`
	Hostname    string `json:"hostname"`
	Username    string `json:"username"`
	Location    string `json:"location"`
	Fingerprint string `json:"fingerprint"`
	Port        int    `json:"port"`
	MAC         string `json:"mac,omitempty"`
}

func MakeEnvelope(msgType, from, to, room string, payload interface{}) ([]byte, error) {
	var raw json.RawMessage
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		raw = b
	}
	return json.Marshal(Envelope{
		Type:    msgType,
		From:    from,
		To:      to,
		Room:    room,
		Payload: raw,
	})
}
