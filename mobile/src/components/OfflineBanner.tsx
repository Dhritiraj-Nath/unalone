import React from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { Ionicons } from '@expo/vector-icons';
import { useApp } from '../context/AppContext';
import { useTheme } from '../hooks/useTheme';

interface OfflineBannerProps {
  message?: string;
  onRetry?: () => void;
}

export function OfflineBanner({
  message = 'You’re offline. Messages you send will wait until you reconnect.',
  onRetry,
}: OfflineBannerProps) {
  const { preview } = useApp();
  const theme = useTheme(preview.themeOverride);

  return (
    <View
      accessible
      accessibilityRole="alert"
      accessibilityLiveRegion="polite"
      style={[
        styles.banner,
        {
          backgroundColor: theme.colors.warningBg,
          borderColor: theme.colors.border,
          borderRadius: theme.radii.card,
          paddingHorizontal: theme.spacing.sm,
          paddingVertical: theme.spacing.xs,
          marginBottom: theme.spacing.xs,
        },
      ]}
    >
      <Ionicons
        name="cloud-offline-outline"
        size={20}
        color={theme.colors.warningText}
        style={styles.icon}
        accessibilityElementsHidden
        importantForAccessibility="no"
      />
      <Text
        style={[
          theme.typography.caption,
          styles.text,
          { color: theme.colors.warningText },
        ]}
      >
        {message}
      </Text>
      {onRetry ? (
        <Pressable
          onPress={onRetry}
          accessibilityRole="button"
          accessibilityLabel="Retry connection"
          style={({ pressed }) => [
            styles.retryButton,
            {
              minHeight: theme.minTouchTarget,
              minWidth: theme.minTouchTarget,
              borderRadius: theme.radii.pill,
              backgroundColor: theme.colors.card,
            },
            pressed && { opacity: 0.85 },
          ]}
        >
          <Text style={[theme.typography.caption, { color: theme.colors.text }]}>
            Retry
          </Text>
        </Pressable>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  banner: {
    flexDirection: 'row',
    alignItems: 'center',
    borderWidth: StyleSheet.hairlineWidth,
  },
  icon: {
    marginRight: 8,
  },
  text: {
    flex: 1,
  },
  retryButton: {
    marginLeft: 8,
    paddingHorizontal: 14,
    justifyContent: 'center',
    alignItems: 'center',
  },
});
