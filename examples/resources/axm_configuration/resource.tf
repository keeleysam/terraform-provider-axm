# A Configuration that requires a password soon after the screen saver starts on Macs. The profile can also come from a file, for example file("${path.module}/profiles/screensaver.mobileconfig"). It is stored in state and shown in plans, so keep secrets such as Wi-Fi passwords out of it or treat state as sensitive.
resource "axm_configuration" "screensaver" {
  name = "Screen saver password"

  # Leave this out to let Apple work out the platforms from the profile's payloads.
  configured_for_platforms = ["PLATFORM_MACOS"]

  configuration_profile = <<-EOT
    <?xml version="1.0" encoding="UTF-8"?>
    <!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
    <plist version="1.0">
    <dict>
      <key>PayloadContent</key>
      <array>
        <dict>
          <key>PayloadDisplayName</key>
          <string>Screen saver</string>
          <key>PayloadIdentifier</key>
          <string>com.example.screensaver.settings</string>
          <key>PayloadType</key>
          <string>com.apple.screensaver</string>
          <key>PayloadUUID</key>
          <string>0B6C3C55-9B1E-4E4F-8C1D-6A2F3E7B9D10</string>
          <key>PayloadVersion</key>
          <integer>1</integer>
          <key>askForPassword</key>
          <true/>
          <key>askForPasswordDelay</key>
          <integer>5</integer>
        </dict>
      </array>
      <key>PayloadDisplayName</key>
      <string>Screen saver password</string>
      <key>PayloadIdentifier</key>
      <string>com.example.screensaver</string>
      <key>PayloadType</key>
      <string>Configuration</string>
      <key>PayloadUUID</key>
      <string>5D7E1A2B-3C4D-4E5F-8A9B-0C1D2E3F4A5B</string>
      <key>PayloadVersion</key>
      <integer>1</integer>
    </dict>
    </plist>
  EOT

  # Optional: Apple generates a name from the Configuration's ID when this is left out.
  filename = "Screensaver.mobileconfig"
}
