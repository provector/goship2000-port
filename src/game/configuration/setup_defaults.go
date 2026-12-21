package configuration

import (
	"gunship2000-assets/internal/atmosphere"
	"gunship2000-assets/internal/distance"
)

// Shared player defaults and wording. IDs/JSON keys are behavior; labels and
// tooltips are editable presentation. No tview dependency belongs in this package.
type MusicMode string

const (
	MusicAll           MusicMode = "all"
	MusicBackgroundOff MusicMode = "background_off"
	MusicOff           MusicMode = "off"
)

type AudioConfig struct {
	AudioEditions
	MusicMode MusicMode `json:"music_mode"`
}
type Text struct {
	Label   string                `json:"label"`
	Tooltip string                `json:"tooltip"`
	Choices map[string]ChoiceText `json:"choices,omitempty"`
}
type ChoiceText struct {
	Label   string `json:"label"`
	Tooltip string `json:"tooltip,omitempty"`
}
type Development struct {
	Seed            uint64  `json:"seed"`
	TickRate        float64 `json:"tick_rate"`
	PreviewRate     float64 `json:"preview_rate"`
	Arrangement     int     `json:"arrangement"`
	CockpitAircraft int     `json:"cockpit_aircraft"`
	Pointer         bool    `json:"pointer"`
	PointerX        int     `json:"pointer_x"`
	PointerY        int     `json:"pointer_y"`
	VisualPaused    bool    `json:"visual_paused"`
}

const (
	CareerEndOriginal = "original"
	CareerEndPort     = "port"
)

// SurfaceTuning is independent of the graphics presets. An empty Mode
// denotes a missing group. Zero limits are the Infinite menu positions.
// Keep false flags and zero strength explicit when merging older JSON.
type SurfaceTuning struct {
	Mode     string `json:"mode"`
	Altitude int    `json:"altitude_ft"`
	Range    int    `json:"range_m"`
	Percent  int    `json:"percent"`
	Disabled bool   `json:"disabled"`
	Slopes   bool   `json:"slopes"`
	Motion   bool   `json:"motion"`
}

type Config struct {
	GroundDetail                SurfaceTuning       `json:"ground_detail,omitzero"`
	WaterDetail                 SurfaceTuning       `json:"water_detail,omitzero"`
	GraphicsMemory              GraphicsMemory      `json:"graphics_presets,omitzero"`
	GPU                         GraphicsDevice      `json:"graphics_device"`
	ModernDefaultsApplied       bool                `json:"modern_defaults_applied"`
	Atmosphere                  atmosphere.Settings `json:"atmosphere_debug"`
	ModernLongbow               bool                `json:"modern_longbow"`
	ModernVisibility            bool                `json:"modern_visibility"`
	CareerEndPresentation       string              `json:"career_end_presentation,omitempty"`
	SetupUIScaleQuarters        int                 `json:"setup_ui_scale_quarters"`
	ControllerPointerSpeed      int                 `json:"controller_pointer_speed"`
	DrawFPSCPU                  bool                `json:"draw_fps_cpu"`
	Logging                     Logging             `json:"logging"`
	Development                 Development         `json:"development"`
	FormatVersion               int                 `json:"format_version"`
	Original                    string              `json:"original"`
	OriginalSource              string              `json:"original_source"`
	OriginalCustom              string              `json:"original_custom,omitempty"`
	AmigaSquadFormationAmbience bool                `json:"amiga_squad_formation_ambience"`
	AmigaInstallation           string              `json:"amiga_installation"`
	Assets                      string              `json:"assets"`
	Saves                       string              `json:"saves"`
	WindowWidth                 int                 `json:"window_width"`
	WindowHeight                int                 `json:"window_height"`
	LegacyCopyProtection        bool                `json:"legacy_copy_protection"`
	SimplifiedFields            bool                `json:"simplified_memory_pattern_rendering"`
	SquarePixels                bool                `json:"square_pixels"`
	Fullscreen                  bool                `json:"fullscreen"`
	BorderlessFullscreen        bool                `json:"borderless_fullscreen"`
	FadeMilliseconds            int                 `json:"fade_milliseconds"`
	Audio                       AudioConfig         `json:"audio"`
	SoundEffectsEnabled         bool                `json:"sound_effects_enabled"`
	MusicEnabled                bool                `json:"music_enabled"`
	SpeechEnabled               bool                `json:"speech_enabled"`
	MusicVolume                 int                 `json:"music_volume"`
	SoundEffectsVolume          int                 `json:"sound_effects_volume"`
	LastMusicVolume             int                 `json:"last_music_volume"`
	LastEffectsVolume           int                 `json:"last_effects_volume"`
	ReplayMaxMiB                int                 `json:"replay_max_mib"`
	Runtime                     RuntimeOptions      `json:"runtime"`
	UI                          map[string]Text     `json:"ui"`
}

const DefaultOriginal = "original"
const DefaultAmigaInstallation = "original"

const (
	OriginalUnselected = "unselected"
	OriginalCustom     = "custom"
	OriginalSteam      = "steam"
	OriginalGOG        = "gog"
)

const DefaultWindowWidth, DefaultWindowHeight = 1024, 768

func DefaultConfig() Config {
	r := Defaults()
	r.Distance = distance.Settings{Terrain: 5, Objects: 5} // 15x15 terrain, 13x13 objects
	r.SimulationResolution = "640x480"
	r.SimulationRenderScale = 2
	r.FloatingGeometry = true
	return Config{GPU: GraphicsDevice{OpenGL: true, Legacy: true, Weather: atmosphere.ModernWeather()}, ModernDefaultsApplied: true, Atmosphere: atmosphere.Defaults(), ModernVisibility: true, ModernLongbow: true, CareerEndPresentation: CareerEndPort, SetupUIScaleQuarters: 4, Logging: DefaultLogging(), FormatVersion: 1, Development: Development{Seed: 1, TickRate: 70, PreviewRate: 12, Arrangement: 0, CockpitAircraft: -1, Pointer: true, PointerX: 184, PointerY: 70}, Original: DefaultOriginal, OriginalSource: OriginalUnselected, Assets: "assets", Saves: "saves", WindowWidth: DefaultWindowWidth, WindowHeight: DefaultWindowHeight, SimplifiedFields: false, LegacyCopyProtection: false, FadeMilliseconds: 150, Audio: AudioConfig{MusicMode: MusicAll, AudioEditions: UniformEditions(EditionPC)}, SoundEffectsEnabled: true, MusicEnabled: true, SpeechEnabled: true, MusicVolume: 100, SoundEffectsVolume: 100, LastMusicVolume: 100, LastEffectsVolume: 100, ReplayMaxMiB: 128, Runtime: r, UI: DefaultText()}
}
func DefaultText() map[string]Text {
	editionText := func(label, help string) Text {
		return Text{Label: label, Tooltip: help, Choices: map[string]ChoiceText{"pc": {Label: "PC (AdLib/SB)"}, "amiga": {Label: "Amiga"}, "custom": {Label: "Custom"}}}
	}
	return map[string]Text{

		"port_preset":             {Label: "Game Preset", Tooltip: "Set graphics, visibility, Longbow cockpit, career ending, avoidance and legacy copy protection together. Adjust individual options for Custom.", Choices: map[string]ChoiceText{"original": {Label: "Original"}, "modern": {Label: "Modern"}, "custom": {Label: "Custom"}}},
		"visibility":              {Label: "Visibility", Tooltip: "Modern fades distant scenery according to Intel. Clear in preflight keeps the view clear.", Choices: map[string]ChoiceText{"original": {Label: "Original"}, "modern": {Label: "Modern"}}},
		"longbow_cockpit":         {Label: "Longbow Cockpit", Tooltip: "Use the original Apache panel or the dual-display Longbow panel.", Choices: map[string]ChoiceText{"original": {Label: "Original"}, "modern": {Label: "Modern"}}},
		"career_end_presentation": {Label: "Career End Presentation", Tooltip: "Original uses the original crew screen. Port uses dedicated career-ending artwork.", Choices: map[string]ChoiceText{CareerEndOriginal: {Label: "Original"}, CareerEndPort: {Label: "Port"}}},
		"sound_preset":            editionText("Sound Preset", "Set music, menu and simulation effects, speech and rotor together. Mixed selections show Custom. Volume and mute are independent."),
		"music_edition":           editionText("Music", "Set every eligible playlist entry together. Mixed selections show Custom. Logo and title retain PC music."),
		"music_playlist":          {Label: "Music Playlist", Tooltip: "Choose and preview a rendition for each music event. Save the draft to keep it in this session."},
		"menu_effects_edition":    editionText("Menu Sound Effects", "Choose the edition for supported front-end and animated introduction effects."),
		"sim_effects_edition":     editionText("Sim Sound Effects", "Choose the edition for supported flight, landing and crash effects, including replay."),
		"effects_edition":         editionText("Sound Effects", "Use Amiga sounds for supported actions. Other effects use PC audio."),
		"speech_edition":          editionText("Speech", "Choose PC or Amiga radio speech. Missing Amiga resources use PC speech."),
		"rotor_edition":           editionText("Rotor", "Choose the player helicopter rotor. Amiga uses the prepared flight sounds when available and otherwise uses PC audio."),
		"swap_yaw_roll_axis":      {Label: "Swap Yaw/Rotor and Roll/Bank", Tooltip: "Swap the controller inputs for banking and turning in flight. Menus use the original axes."},
		"terminal_target":         {Label: "Terminal Target", Tooltip: "With Show Log on, Custom opens a log window. System uses the console when available.", Choices: map[string]ChoiceText{"system": {Label: "System"}, "custom": {Label: "Custom"}}},
		"logging":                 {Label: "LOGGING", Tooltip: "Choose which game messages to display or keep in a log file."},
		"show_log":                {Label: "Show Log", Tooltip: "Show game messages as they happen. You can close the log window and continue playing."},
		"log_level":               {Label: "Log Level", Tooltip: "Choose the least severe message to show or save. DEBUG includes the most detail.", Choices: map[string]ChoiceText{"DEBUG": {Label: "DEBUG"}, "INFO": {Label: "INFO"}, "WARN": {Label: "WARN"}, "ERROR": {Label: "ERROR"}}},
		"write_log":               {Label: "Write Log", Tooltip: "Write filtered messages to the text log. Recent crash diagnostics are kept even with both outputs off."},
		"log_limit":               {Label: "Log File Limit (MB)", Tooltip: "Total recent text log size in MB, shared between the current and previous files."},
		"log_name":                {Label: "Log File Name", Tooltip: "Choose a filename for the game log. Its full location appears below."},
		"back":                    {Label: "<-- Back", Tooltip: "Return one menu level. Backspace also goes back when you are not typing."},
		"save":                    {Label: "Save & Exit", Tooltip: "Save your settings and controller changes, then close SETUP."},
		"discard":                 {Label: "Discard Changes", Tooltip: "Close SETUP and leave your saved settings as they were."},
		"graphics":                {Label: "GRAPHICS", Tooltip: "Choose how the game looks and how often it draws a frame."},
		"sound":                   {Label: "SOUND", Tooltip: "Adjust music, sound effects and speech for the whole game."},
		"controls":                {Label: "CONTROLS", Tooltip: "Select a controller, assign its buttons and axes, and check its response."},
		"settings":                {Label: "PORT SETTINGS", Tooltip: "Choose the original game folder, recording size and flight preferences."},
		"debug":                   {Label: "DEBUG", Tooltip: "Adjust advanced options, logging and the on-screen performance display."},
		"render_scale":            {Label: "Sim Rendering Resolution", Tooltip: "Choose the detail of the 3D picture. Higher resolutions can draw more slowly.", Choices: map[string]ChoiceText{"1": {Label: "320x200 (Legacy)"}, "2": {Label: "640x480 (VGA High)"}, "400x300": {Label: "400x300"}, "1600x1200": {Label: "1600x1200"}, "800x600": {Label: "800x600 (SVGA)"}, "1024x768": {Label: "1024x768"}, "1280x1024": {Label: "1280x1024"}}},
		"game_window":             {Label: "Window", Tooltip: "Choose the game window size or fullscreen style. Borderless F covers the current desktop. SETUP stays windowed."},
		"initial_window":          {Label: "Initial Window Resolution", Tooltip: "Sets the game window size at startup. You can resize it later. The 3D rendering resolution stays the same."},
		"fullscreen":              {Label: "Fullscreen", Tooltip: "Switch between a window and fullscreen. The 3D resolution stays the same."},
		"vsync":                   {Label: "Vertical Sync", Tooltip: "Ask OpenGL to wait for display refresh. Framerate remains the upper limit."},
		"presentation":            {Label: "Framerate", Tooltip: "Press Enter to switch between ten stepped poses per second and smooth motion. Flight speed stays the same.", Choices: map[string]ChoiceText{"stepped": {Label: "10fps (Legacy)"}, "smooth": {Label: "60fps"}}},

		"legacy_defaults": {Label: "Load Legacy Defaults", Tooltip: "Preview original resolution, stepped motion and Integer rendering."},
		"modern_defaults": {Label: "Load Modern Defaults", Tooltip: "Preview 640x480, smooth motion and Floating rendering."},
		"draw_fps_cpu":    {Label: "Draw FPS/CPU/GPU", Tooltip: "INT, FP or GL shows the active world. CPU 100% is one core. GPU is this process, GPU* the whole device. ms times GL world work."},

		"renderer":                       {Label: "Rendering", Tooltip: "Integer uses Original range. Floating restores saved grids. OpenGL draws flight views including cockpit, mast and secondary cameras. Alt+O switches in flight."},
		"adapter":                        {Label: "Graphics Adapter", Tooltip: "Request on next game launch. Linux PRIME where available. On Windows choose the game in Settings > Display > Graphics."},
		"terrain_distance":               {Label: "Terrain Drawing Distance", Tooltip: "Integer uses Original and keeps saved distances. OpenGL adds Entire Map. Reducing terrain limits objects."},
		"object_distance":                {Label: "Object Drawing Distance", Tooltip: "Integer uses Original. Entire Map objects require OpenGL and Entire Map terrain."},
		"object_lod":                     {Label: "Object LOD", Tooltip: "Use palette silhouettes for tiny distant static structures in floating geometry."},
		"vegetation_lod":                 {Label: "Vegetation LOD", Tooltip: "Keep five tree crowns per cluster and simplify small trees in floating geometry."},
		"pattern_motion":                 {Label: "Memory Pattern", Tooltip: "OpenGL only. Software Replica follows the original scanlines. Wind Cycle uses mission wind to animate six staggered patterns."},
		"atmospheric_visibility":         {Label: "Atmospheric Visibility", Tooltip: "Edit Modern visibility and individual OpenGL weather effects."},
		"weather_mode":                   {Label: "Weather Renderer", Tooltip: "OpenGL only. Enhanced uses mission effects. Combined retains original rain too."},
		"weather_effect":                 {Label: "Edit Weather Effect", Tooltip: "Select one effect to tune. This does not force the effect during flight."},
		"weather_intensity":              {Label: "Intensity", Tooltip: "Adjust the appearance of the selected effect."},
		"weather_density":                {Label: "Density", Tooltip: "Number of particles for the selected effect, where applicable."},
		"weather_wind":                   {Label: "Wind Influence", Tooltip: "Response of particles to mission wind."},
		"weather_speed":                  {Label: "Motion Speed", Tooltip: "Animation speed for the selected effect."},
		"weather_reset":                  {Label: "Reset Effect", Tooltip: "Restore only the selected effect to 50%."},
		"force_visibility":               {Label: "Force Visibility", Tooltip: "Override atmospheric fading for visual testing. Uses the mission's palette."},
		"edit_profile":                   {Label: "Edit Profile", Tooltip: "Select a profile to edit independently. Force Visibility controls the preview."},
		"profile_start":                  {Label: "Fade Start", Tooltip: "Start of progressive fading in NAV km. Excellent uses the gap to Full Fade as the edge width."},
		"profile_full":                   {Label: "Full Fade Distance", Tooltip: "Maximum fade in NAV km. Steps are 0.128 km. Equal distances disable the fade."},
		"profile_amount":                 {Label: "Maximum Attenuation", Tooltip: "Choose the strongest blend towards the palette horizon. Zero disables it."},
		"profile_curve":                  {Label: "Fade Curve", Tooltip: "Smooth, Linear or Dense. Dense reaches high opacity sooner."},
		"reset_profile":                  {Label: "Reset Profile", Tooltip: "Reset just the profile being edited."},
		"excellent_fade_start":           {Label: "Excellent Fade Start", Tooltip: "Excellent visibility always has atmospheric fading disabled."},
		"good_fade_start":                {Label: "Good Fade Start", Tooltip: "Fade start as a percentage of 73,728 world units. 100% disables fading."},
		"limited_fade_start":             {Label: "Limited Fade Start", Tooltip: "Fade start as a percentage of 73,728 world units. 100% disables fading."},
		"poor_fade_start":                {Label: "Poor Fade Start", Tooltip: "Fade start as a percentage of 73,728 world units. 100% disables fading."},
		"maximum_attenuation":            {Label: "Base Attenuation", Tooltip: "Limited uses this strength at long range. Attenuation Divergence lowers it for Good and raises it for Poor."},
		"attenuation_divergence":         {Label: "Attenuation Divergence", Tooltip: "At 0%, Good, Limited and Poor share the base strength. Higher values weaken Good and strengthen Poor. With both sliders at 50%, the strengths are 25%, 50% and 75%."},
		"reset_atmosphere":               {Label: "Reset Defaults", Tooltip: "Restore Automatic and all four independent profiles."},
		"improved_visibility":            {Label: "Improved Visibility", Tooltip: "Recheck rejected terrain and models near the view edges. Disable for original culling."},
		"floating":                       {Label: "Floating Point Rendering", Tooltip: "On reduces wobble as the camera moves. Off uses the original integer geometry.", Choices: map[string]ChoiceText{"off": {Label: "Off"}, "on": {Label: "On"}}},
		"effects_enabled":                {Label: "Sound Effects Enabled", Tooltip: "Turn sound effects off or restore their previous volume."},
		"effects_volume":                 {Label: "Sound Effects Volume", Tooltip: "Set effects volume from 0 to 100%. Use Left/Right for one point or Page Up/Down for ten. Zero mutes effects."},
		"music_enabled":                  {Label: "Music Enabled", Tooltip: "Turn music off or restore its previous volume."},
		"music_volume":                   {Label: "Music Volume", Tooltip: "Set music volume from 0 to 100%. Use Left/Right for one point or Page Up/Down for ten. Zero mutes music."},
		"speech":                         {Label: "Speech Enabled", Tooltip: "Play spoken radio calls. Turning speech off keeps the written messages."},
		"collective_mode":                {Label: "Collective Mode", Tooltip: "Choose how the selected controller changes lift or holds height."},
		"collective_source_override":     {Label: "Collective source override", Tooltip: "Select a spring-centered stick or a slider. None chooses automatically."},
		"reset_bindings":                 {Label: "Reset bindings", Tooltip: "Clear this controller’s bindings. Keep its preferences and other profiles."},
		"basic_controls":                 {Label: "Basic Controls", Tooltip: "Assign flight axes, selectors and weapon switching one at a time or by wizard."},
		"joystick":                       {Label: "Joystick / Controller", Tooltip: "Select a controller. None leaves keyboard and mouse available."},
		"calibration":                    {Label: "Calibration (preview)", Tooltip: "Move the controller to preview its response. The center dead zone is 5%."},
		"advanced_controls":              {Label: "Advanced Controls", Tooltip: "Assign controls to individual commands and check their keyboard shortcuts."},
		"advanced_axis":                  {Label: "Advanced Axis", Tooltip: "Assign split flight axes and set the shared axis button threshold."},
		"recording":                      {Label: "Replay recording budget (MiB)", Tooltip: "Limit the size of each new film to 1–1024 MiB. Larger limits allow longer recordings."},
		"avoidance_policy":               {Label: "Avoidance", Tooltip: "Choose how your aircraft handles a sudden rise when collision avoidance is enabled.", Choices: map[string]ChoiceText{"legacy": {Label: "Legacy", Tooltip: "Uses the original avoidance response. A steep rise can still cause a collision."}, "corrected": {Label: "Corrected", Tooltip: "Can lift the aircraft abruptly to clear a steep edge."}}},
		"controller_pointer_speed":       {Label: "Controller Pointer Speed", Tooltip: "Changes controller pointer movement only. Zero uses the original speed. Use Left/Right to adjust."},
		"mouse_capture":                  {Label: "Mouse capture", Tooltip: "Click inside the game to capture the pointer. Ctrl+F10 releases it. Disabled keeps the pointer free.", Choices: map[string]ChoiceText{"click": {Label: "Click to capture"}, "disabled": {Label: "Disabled"}}},
		"fade":                           {Label: "Scene fade (milliseconds)", Tooltip: "Set the duration of screen fades from 0 to 2000 milliseconds. Zero switches fades off."},
		"convert_replays":                {Label: "Convert/Update Replays", Tooltip: "Convert old films in the saved recording location. Keep the originals in legacy-originals."},
		"rebuild":                        {Label: "Rebuild Assets", Tooltip: "Prepare fresh graphics and audio from the original installation. Keep SETUP open until it finishes."},
		"legacy_copy_protection":         {Label: "Legacy Copy Protection", Tooltip: "On requires the matching GPS code before you can open the APU cover. Off starts preflight with the radio locked on."},
		"field_pattern":                  {Label: "Simplified Mem-pattern rendering", Tooltip: "On draws brown European fields with a fine checker. Off draws short horizontal streaks."},
		"enemy_ai":                       {Label: "Disable Enemy AI", Tooltip: "On stops enemies from choosing new targets, pursuing and firing in new sorties. They can still move, and weapons already in flight remain dangerous."},
		"wingmen_ai":                     {Label: "Disable Wingmen AI", Tooltip: "On stops wingmen from choosing their own targets, firing and retasking in new sorties. They still follow your orders and return to base."},
		"advanced":                       {Label: "Advanced", Tooltip: "Adjust game folders, input timing and preview settings."},
		"dev_seed":                       {Label: "Preview effects seed", Tooltip: "Use the same number to repeat the office preview effects."},
		"tick_rate":                      {Label: "Preview UI tick rate", Tooltip: "Office preview updates per second, above 0 and up to 1000."},
		"preview_rate":                   {Label: "Preview visual rate", Tooltip: "Animation updates per second in the scene preview, above 0 and up to 1000."},
		"arrangement":                    {Label: "Preview arrangement", Tooltip: "Choose cockpit layout 0–3 for the scene preview."},
		"cockpit_aircraft":               {Label: "Preview cockpit aircraft", Tooltip: "Choose cockpit artwork 0–7 for the preview. Use -1 for the preview aircraft’s own cockpit."},
		"pointer":                        {Label: "Preview pointer", Tooltip: "Show the pointer in the preview."},
		"pointer_x":                      {Label: "Preview pointer X", Tooltip: "Starting horizontal position of the preview pointer, from 0 at the left to 319 at the right."},
		"pointer_y":                      {Label: "Preview pointer Y", Tooltip: "Starting vertical position of the preview pointer, from 0 at the top to 199 at the bottom."},
		"visual_paused":                  {Label: "Preview visual pause", Tooltip: "Start the scene preview paused."},
		"cli_commands":                   {Label: "Diagnostic operations (CLI only)", Tooltip: "View command-line options for inspecting films, preparing assets and opening previews."},
		"saves_location":                 {Label: "Saves Location", Tooltip: "Folder for settings, pilots, missions, recordings and reports. Save & Exit to switch. An empty folder receives a verified copy."},
		"amiga_squad_formation_ambience": {Label: "Amiga Squad Formation Ambience", Tooltip: "Hear up to two nearby squad helicopters with any sound preset. Uses the effects volume."},
		"amiga_installation":             {Label: "Amiga Installation", Tooltip: "Folder containing compatible AGA sound banks in LHA/LZH, installed-game WHDLoad ZIP, or supported AGA ADF images. Defaults to original/ beside the application. Relative paths start at the application folder."},
		"original":                       {Label: "Original Installation", Tooltip: "Choose a detected Steam or GOG installation, or enter a Custom folder. Only a store choice can fall back to the other store."},
		"assets":                         {Label: "Prepared assets", Tooltip: "Choose the prepared graphics and audio folder. Rebuild Assets replaces only the default assets folder."},
		"saves":                          {Label: "Career saves", Tooltip: "Choose the folder for careers, films and editable missions. Relative paths start in the folder containing your settings."},
		"square_pixels":                  {Label: "Square pixel display", Tooltip: "Off shows the original picture in 4:3. On uses square pixels for a wider picture."},
		"music_mode":                     {Label: "Music selection", Tooltip: "All music includes the office theme. Title music only skips the office theme and keeps debrief music. Off mutes all music.", Choices: map[string]ChoiceText{"all": {Label: "All music"}, "background_off": {Label: "Title music only"}, "off": {Label: "Off"}}},
		"gps_divisor":                    {Label: "GPS Cursor Speed", Tooltip: "Tap an arrow for one GPS step. Higher levels move faster when held."},
		"repeat_delay":                   {Label: "Collective repeat delay (ms)", Tooltip: "Wait 0–2000 milliseconds before a held collective or jammer key starts repeating."},
		"repeat_interval":                {Label: "Collective repeat interval (ms)", Tooltip: "Wait 99–2000 milliseconds between repeats of a held collective or jammer key."},
		"queue":                          {Label: "Command queue capacity", Tooltip: "Keep up to 1–256 waiting flight commands. A smaller limit can drop quick bursts of input."},
	}
}

// Zero and enabled state are coupled only by explicit SETUP edits. Reading an
// existing valid document never normalizes or rewrites a hand-edited preference.
func (c *Config) SetVolume(music bool, n int) {
	if n < 0 {
		n = 0
	}
	if n > 100 {
		n = 100
	}
	if music {
		c.MusicVolume = n
		c.MusicEnabled = n > 0
		if n > 0 && c.Audio.MusicMode == MusicOff {
			c.Audio.MusicMode = MusicAll
		}
		if n > 0 {
			c.LastMusicVolume = n
		}
	} else {
		c.SoundEffectsVolume = n
		c.SoundEffectsEnabled = n > 0
		if n > 0 {
			c.LastEffectsVolume = n
		}
	}
}
func (c *Config) ToggleChannel(music bool) {
	if music {
		if c.MusicEnabled && c.MusicVolume > 0 && c.Audio.MusicMode != MusicOff {
			c.LastMusicVolume = c.MusicVolume
			c.MusicVolume = 0
			c.MusicEnabled = false
		} else {
			n := c.LastMusicVolume
			if c.MusicVolume > 0 {
				n = c.MusicVolume
			}
			if n < 1 {
				n = 100
			}
			c.SetVolume(true, n)
		}
	} else {
		if c.SoundEffectsEnabled && c.SoundEffectsVolume > 0 {
			c.LastEffectsVolume = c.SoundEffectsVolume
			c.SoundEffectsVolume = 0
			c.SoundEffectsEnabled = false
		} else {
			n := c.LastEffectsVolume
			if c.SoundEffectsVolume > 0 {
				n = c.SoundEffectsVolume
			}
			if n < 1 {
				n = 100
			}
			c.SetVolume(false, n)
		}
	}
}
