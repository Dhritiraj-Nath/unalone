import React from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { Ionicons } from '@expo/vector-icons';
import { useApp } from '../context/AppContext';
import { useTheme } from '../hooks/useTheme';

export type StatusKind =
  | 'open'
  | 'approval'
  | 'joined'
  | 'hosting'
  | 'pending'
  | 'full'
  | 'closed'
  | 'rejected';

interface StatusConfig {
  label: string;
  icon: keyof typeof Ionicons.glyphMap;
  tone: 'success' | 'warning' | 'info' | 'neutral' | 'danger';
}

const STATUS_MAP: Record<StatusKind, StatusConfig> = {
  open: { label: 'Open join', icon: 'enter-outline', tone: 'success' },
  approval: { label: 'Request required', icon: 'hand-left-outline', tone: 'info' },
  joined: { label: 'Joined', icon: 'checkmark-circle-outline', tone: 'success' },
  hosting: { label: 'Hosting', icon: 'home-outline', tone: 'info' },
  pending: { label: 'Request sent', icon: 'time-outline', tone: 'warning' },
  full: { label: 'Full', icon: 'people-outline', tone: 'neutral' },
  closed: { label: 'Closed', icon: 'lock-closed-outline', tone: 'neutral' },
  rejected: { label: 'Not added', icon: 'close-circle-outline', tone: 'danger' },
};

interface StatusBadgeProps {
  kind: StatusKind;
  labelOverride?: string;
}

/**
 * Always communicates status using icon + text + subtle background color,
 * never color alone (docs/ui-ux-spec.md §1).
 */
export function StatusBadge({ kind, labelOverride }: StatusBadgeProps) {
  const { preview } = useApp();
  const theme = useTheme(preview.themeOverride);
  const config = STATUS_MAP[kind];
  const text = labelOverride ?? config.label;

  let bg = theme.colors.neutralBg;
  let fg = theme.colors.neutralText;

  switch (config.tone) {
    case 'success':
      bg = theme.colors.successBg;
      fg = theme.colors.successText;
      break;
    case 'warning':
      bg = theme.colors.warningBg;
      fg = theme.colors.warningText;
      break;
    case 'info':
      bg = theme.colors.infoBg;
      fg = theme.colors.infoText;
      break;
    case 'danger':
      bg = theme.colors.dangerBg;
      fg = theme.colors.dangerText;
      break;
    case 'neutral':
    default:
      break;
  }

  return (
    <View
      accessible
      accessibilityRole="text"
      accessibilityLabel={`Status: ${text}`}
      style={[
        styles.badge,
        {
          backgroundColor: bg,
          borderColor: theme.colors.border,
          borderWidth: 1.5,
          borderRadius: theme.radii.sm,
          paddingHorizontal: theme.spacing.xs + 2,
          paddingVertical: theme.spacing.tight,
        },
      ]}
    >
      <Ionicons
        name={config.icon}
        size={14}
        color={fg}
        style={styles.icon}
        accessibilityElementsHidden
        importantForAccessibility="no"
      />
      <Text style={[theme.typography.caption, { color: fg }]}>{text}</Text>
    </View>
  );
}

const styles = StyleSheet.create({
  badge: {
    flexDirection: 'row',
    alignItems: 'center',
    alignSelf: 'flex-start',
  },
  icon: {
    marginRight: 4,
  },
});
