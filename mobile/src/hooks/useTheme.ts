import { useMemo } from 'react';
import { useColorScheme } from 'react-native';
import { ColorSchemeName, getTheme, Theme } from '../theme/tokens';

/**
 * Resolves the Warm Circle theme based on the OS light/dark appearance.
 */
export function useTheme(overrideScheme?: ColorSchemeName): Theme {
  // Default to the crisp, bright Light theme so screens feel clean and vivid out of the box.
  // Users can still switch to Dark mode anytime inside Profile.
  const resolved: ColorSchemeName = overrideScheme ?? 'light';

  return useMemo(() => getTheme(resolved), [resolved]);
}
