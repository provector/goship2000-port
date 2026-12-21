package configuration

import "fmt"

// PortPreset describes the current draft. It never takes precedence over
// individual preferences or requires another key in an existing document.
func (c *Config) PortPreset() string {
	if c.ModernLongbow && c.ModernVisibility && c.CareerEndPresentation == CareerEndPort && c.Runtime.AvoidancePolicy == AvoidanceCorrected && !c.LegacyCopyProtection {
		return "modern"
	}
	if !c.ModernLongbow && !c.ModernVisibility && c.CareerEndPresentation == CareerEndOriginal && c.Runtime.AvoidancePolicy == AvoidanceLegacy && c.LegacyCopyProtection {
		return "original"
	}
	return "custom"
}
func (c *Config) ApplyPortPreset(name string) error {
	switch name {
	case "original":
		c.ModernLongbow = false
		c.ModernVisibility = false
		c.CareerEndPresentation = CareerEndOriginal
		c.Runtime.AvoidancePolicy = AvoidanceLegacy
		c.LegacyCopyProtection = true
	case "modern":
		c.ModernLongbow = true
		c.ModernVisibility = true
		c.CareerEndPresentation = CareerEndPort
		c.Runtime.AvoidancePolicy = AvoidanceCorrected
		c.LegacyCopyProtection = false
	default:
		return fmt.Errorf("unknown port preset %q", name)
	}
	return nil
}
