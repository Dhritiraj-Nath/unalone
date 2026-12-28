import { Platform, TextStyle, ViewStyle } from 'react-native';

export type ColorSchemeName = 'light' | 'dark';

export interface ThemeColors {
  background: string;
  card: string;
  surfaceMuted: string;
  text: string;
  textSecondary: string;
  accent: string;
  accentSoft: string;
  textOnAccent: string;
  border: string;
  shadow: string;
  // Status tones (always paired with icon + text, never color alone)
  successBg: string;
  successText: string;
  warningBg: string;
  warningText: string;
  infoBg: string;
  infoText: string;
  neutralBg: string;
  neutralText: string;
  dangerBg: string;
  dangerText: string;
  // Stylized map placeholder tones
  mapBg: string;
  mapRoad: string;
  mapPark: string;
  mapWater: string;
  hotspotOuter: string;
  hotspotInner: string;
  overlay: string;
}

export const LIGHT_COLORS: ThemeColors = {
  background: '#FFFDF5',
  card: '#FFFFFF',
  surfaceMuted: '#FFE97D',
  text: '#111111',
  textSecondary: '#333333',
  accent: '#2563EB',
  accentSoft: '#DBEAFE',
  textOnAccent: '#FFFFFF',
  border: '#111111',
  shadow: '#111111',
  successBg: '#86EFAC',
  successText: '#052E16',
  warningBg: '#FDE047',
  warningText: '#1A1400',
  infoBg: '#93C5FD',
  infoText: '#0C1E4A',
  neutralBg: '#E5E5E0',
  neutralText: '#111111',
  dangerBg: '#CBD5E1',
  dangerText: '#111111',
  mapBg: '#E0F2FE',
  mapRoad: '#FFFFFF',
  mapPark: '#86EFAC',
  mapWater: '#7DD3FC',
  hotspotOuter: 'rgba(37, 99, 235, 0.22)',
  hotspotInner: 'rgba(37, 99, 235, 0.48)',
  overlay: 'rgba(17, 17, 17, 0.58)',
};

export const DARK_COLORS: ThemeColors = {
  background: '#0D0D0D',
  card: '#191919',
  surfaceMuted: '#262626',
  text: '#F7F7F2',
  textSecondary: '#D4D4CE',
  accent: '#3B82F6',
  accentSoft: '#172554',
  textOnAccent: '#FFFFFF',
  border: '#F7F7F2',
  shadow: '#F7F7F2',
  successBg: '#166534',
  successText: '#DCFCE7',
  warningBg: '#CA8A04',
  warningText: '#FEF9C3',
  infoBg: '#1E40AF',
  infoText: '#DBEAFE',
  neutralBg: '#2E2E2E',
  neutralText: '#F7F7F2',
  dangerBg: '#334155',
  dangerText: '#F8FAFC',
  mapBg: '#111827',
  mapRoad: '#374151',
  mapPark: '#14532D',
  mapWater: '#0C4A6E',
  hotspotOuter: 'rgba(59, 130, 246, 0.28)',
  hotspotInner: 'rgba(59, 130, 246, 0.55)',
  overlay: 'rgba(0, 0, 0, 0.72)',
};

export const SPACING = {
  tight: 4,
  xs: 8,
  sm: 16,
  md: 24,
  lg: 32,
  xl: 40,
} as const;

export const RADII = {
  sm: 2,
  input: 4,
  card: 4,
  pill: 4,
} as const;

export const TOUCH_TARGET = 48;

export const SYSTEM_FONT = Platform.select({
  ios: 'System',
  android: 'Roboto',
  default: 'System',
});

export const TYPOGRAPHY: Record<'screenTitle' | 'sectionTitle' | 'body' | 'label' | 'caption', TextStyle> = {
  screenTitle: {
    fontFamily: SYSTEM_FONT,
    fontSize: 30,
    lineHeight: 34,
    fontWeight: '900',
    letterSpacing: -0.8,
  },
  sectionTitle: {
    fontFamily: SYSTEM_FONT,
    fontSize: 20,
    lineHeight: 24,
    fontWeight: '900',
    letterSpacing: -0.4,
  },
  body: {
    fontFamily: SYSTEM_FONT,
    fontSize: 16,
    lineHeight: 23,
    fontWeight: '500',
  },
  label: {
    fontFamily: SYSTEM_FONT,
    fontSize: 15,
    lineHeight: 20,
    fontWeight: '800',
    letterSpacing: 0.2,
  },
  caption: {
    fontFamily: SYSTEM_FONT,
    fontSize: 13,
    lineHeight: 18,
    fontWeight: '700',
  },
};

export interface Theme {
  scheme: ColorSchemeName;
  isDark: boolean;
  colors: ThemeColors;
  spacing: typeof SPACING;
  radii: typeof RADII;
  typography: typeof TYPOGRAPHY;
  minTouchTarget: number;
  cardShadow: ViewStyle;
}

export function getTheme(scheme: ColorSchemeName): Theme {
  const isDark = scheme === 'dark';
  const colors = isDark ? DARK_COLORS : LIGHT_COLORS;

  const cardShadow: ViewStyle = Platform.select<ViewStyle>({
    ios: {
      shadowColor: colors.shadow,
      shadowOffset: { width: 4, height: 4 },
      shadowOpacity: 1,
      shadowRadius: 0,
    },
    android: {
      elevation: 0,
    },
    default: {
      shadowColor: colors.shadow,
      shadowOffset: { width: 4, height: 4 },
      shadowOpacity: 1,
      shadowRadius: 0,
      // @ts-ignore web-only crisp hard brutalist offset shadow
      boxShadow: `4px 4px 0px ${colors.shadow}`,
    },
  }) ?? {};

  return {
    scheme,
    isDark,
    colors,
    spacing: SPACING,
    radii: RADII,
    typography: TYPOGRAPHY,
    minTouchTarget: TOUCH_TARGET,
    cardShadow,
  };
}
