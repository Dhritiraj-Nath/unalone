import React from 'react';
import {
  Pressable,
  StyleProp,
  StyleSheet,
  View,
  ViewStyle,
} from 'react-native';
import { useApp } from '../context/AppContext';
import { useTheme } from '../hooks/useTheme';

interface WarmCardProps {
  children: React.ReactNode;
  style?: StyleProp<ViewStyle>;
  onPress?: () => void;
  accessibilityLabel?: string;
  accessibilityHint?: string;
  accessibilityRole?: 'button' | 'none' | 'summary';
  padded?: boolean;
  muted?: boolean;
}

export function WarmCard({
  children,
  style,
  onPress,
  accessibilityLabel,
  accessibilityHint,
  accessibilityRole = 'button',
  padded = true,
  muted = false,
}: WarmCardProps) {
  const { preview } = useApp();
  const theme = useTheme(preview.themeOverride);

  const cardStyle: ViewStyle = {
    backgroundColor: muted ? theme.colors.surfaceMuted : theme.colors.card,
    borderRadius: theme.radii.card,
    borderColor: theme.colors.border,
    borderWidth: 2.5,
    padding: padded ? theme.spacing.sm : 0,
    ...theme.cardShadow,
  };

  if (onPress) {
    return (
      <Pressable
        onPress={onPress}
        accessibilityRole={accessibilityRole}
        accessibilityLabel={accessibilityLabel}
        accessibilityHint={accessibilityHint}
        style={({ pressed }) => [
          cardStyle,
          styles.pressable,
          { minHeight: theme.minTouchTarget },
          pressed && { transform: [{ translateX: 2 }, { translateY: 2 }] },
          style,
        ]}
      >
        {children}
      </Pressable>
    );
  }

  return (
    <View
      style={[cardStyle, style]}
      accessibilityLabel={accessibilityLabel}
    >
      {children}
    </View>
  );
}

const styles = StyleSheet.create({
  pressable: {
    justifyContent: 'center',
  },
});
