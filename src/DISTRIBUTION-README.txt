GoShip 2000 1.RC1-W8.7 · Public prerelease

Extract the entire archive into a new folder. Back up your existing
configuration and saves together before upgrading. Existing personal data
and prepared assets are supported. You need your own original Gunship 2000
game files for first use or asset rebuilding. Choose the installation in
SETUP, then run gs2000. Personal storage details follow below.

New installations start with OpenGL (Legacy), which keeps the original
ground, water and weather appearance and uses Software Replica patterns.
Graphics Preset → Modern selects OpenGL (Enhanced), Wind Cycle and
Enhanced weather. You can still choose Software Replica in SETUP.
Switching to Legacy keeps your Enhanced choices for later.

On Linux, close older GAME and SETUP versions before upgrading. If startup
fails, run ./setup or ./gs2000 in a terminal in the extracted directory.
Copy the operation, path and error. Use a readable local directory and
writable player storage. Do not remove lock files or run the game as root.

Longbow cockpit
In SETUP → Port Settings choose Modern for two displays or Original for
the shared Apache cockpit. Z and X cycle the left and right displays.
Thanks to damsonn (damiankadziela81) for the Concept 5 Longbow cockpit
artwork and layout in issue #13 and pull request #17.

On Linux keep the entire lib directory alongside gs2000 and setup.

Try OpenGL
1. In SETUP → Graphics, choose OpenGL (Legacy) or OpenGL (Enhanced)
   under Rendering. To try the full Modern graphics preset in flight,
   press Ctrl+O and choose Graphics Preset → Modern. For automatic
   regional weather, use Realistic visibility before flight. In SETUP,
   choose Modern visibility in Port Settings and save your changes.
2. In flight, Alt+O previews graphics, resolution and drawing distances.
   Terrain limits object range. Finite labels are approximate kilometres.
   Entire Map is available with OpenGL and can be demanding.
3. Ctrl+O opens PORT SETTINGS for presets, cockpit and GPS Cursor Speed.
   Ctrl+Shift+Alt+O opens experimental graphics controls. In Weather Effects choose
   Enhanced for automatic effects or Combined to include original rain too.
   With Rain or Storm active, adjust Rain ambience here. 50% keeps the
   previous level. Use 0% for silence. Enter confirms and Esc cancels.
   Force (Temp) selects a preview. Adjust intensity, density, wind and
   motion separately for each effect. Some effects use only a subset.
   Reset Defaults on this page affects just the selected effect.
   Return to Automatic for the mission's weather. With no active effect,
   select a preview to expose its sliders.
4. In Atmospheric Visibility, the selector previews the profile you edit.
   Use Automatic to return to mission conditions. Enter accepts the draft
   and Escape cancels. Confirmed preferences save at GPS entry or flight
   exit. Temporary weather selections do not carry over to the next launch.
   SETUP also offers weather tuning. Press D at its home screen and open
   DEBUG → Atmospheric Visibility. Scroll down to the weather controls.

If graphics fail, select Floating (Software) or Integer (Software) in
SETUP or Alt+O. Software fallback remains available. When reporting an
issue, include the version, OS, GPU and driver, renderer actually shown
(GL, FP or INT), theatre, camera, time of day, graphics and weather
settings, reproduction steps and an F12 screenshot if helpful. Keep
personal data, recordings and original assets private.

Installation and compatibility


Place your legitimately obtained game files under original/ or choose their location in SETUP. When preparation needs originals, the game also checks local Steam libraries for app 2766090. Run gs2000 to play. On Linux run ./setup or use the supplied launcher. On Windows use setup.exe. Keep the platform SDL2 runtime, support.g2pak and launcher resources with their executables.

The game and SETUP read config.g2pak from Documents/GoShip 2000 on Windows or ~/.goship2000 on Linux. If that folder is unavailable, the installation directory is used. An explicit -app-dir selects a self-contained installation. For a separate personal store set GOSHIP2000_DATA_DIR to an absolute directory. The configured saves directory contains the six player packs under pilots/, missions/, replays/ and SUMMARY.TXT when generated. Reports, import archives, temporary conversion work and screenshots use sibling directories beside the configured saves directory. Back up config.g2pak with the complete saves tree and any import archives. Prepared assets stay under the configured assets directory. Preparation uses the embedded converter without requiring a compiler.

Back up your application configuration and saves together. On first upgrade, close other game and SETUP instances. On first use the game or SETUP verifies and moves installation-local data to an empty personal store. An established destination takes priority and leaves conflicting older installations intact. The GPS catalogue can be edited with the game and SETUP closed: back up config.g2pak, edit gps_codes.json, replace that one entry using ZIP STORE (no compression), and preserve every other entry and its name. Keep codes as five-character strings. Consult GoShip_2000_Copy_Protection_Codes.txt alongside your original game reference.

Third-party notices are in Licenses.txt. support.g2pak is an ordinary ZIP containing helper source, build instructions and notices. Extract the ZIP and see audio-preparation-source/src/internal/audioopl/source/BUILD.md to rebuild the helper. Provide your own original game assets.

Share a native mission by copying its .g2m into saves/missions, or a published portable .g2r into saves/replays. Reopen the library. Matching game resources are required. Old compressed recordings migrate on normal startup when publication and companion identities can be verified. Unfinished recordings stay private. On a new career store an original roster takes precedence over the bundled default roster.

Linux ARM64 (Raspberry Pi 5): Extract the complete package together, including lib/. Start ./gs2000 or ./setup in the extracted directory. The game uses the bundled raylib 6.0 GLES renderer. Use a 64-bit desktop with X11 or XWayland, libX11, glibc 2.38 or newer and a working Mesa EGL/OpenGL ES driver. The bundled window library uses ES 2 functions. The OpenGL world renderer requires an ES 3.0 context. No raylib installation or shell graphics overrides are required.

F12 writes PNG images to screenshots/ beside the configured saves directory. The directory is created on the first capture. Existing development screenshots stay in their original location. The game reports the actual target path if writing fails.
