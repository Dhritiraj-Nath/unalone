import React from 'react';
import {
  ActivityIndicator,
  Pressable,
  StyleProp,
  StyleSheet,
  Text,
  View,
  ViewStyle,
} from 'react-native';
import { Ionicons } from '@expo/vector-icons';
import { useApp } from '../context/AppContext';
import { useTheme } from '../hooks/useTheme';

export type PillButtonVariant = 'primary' | 'secondary' | 'outline' | 'danger' | 'ghost';

interface PillButtonProps {
  label: string;
  onPress: () => void;
  variant?: PillButtonVariant;
  disabled?: boolean;
  loading?: boolean;
  iconName?: keyof typeof Ionicons.glyphMap;
  fullWidth?: boolean;
  accessibilityLabel?: string;
  accessibilityHint?: string;
  style?: StyleProp<ViewStyle>;
}

export function PillButton({
  label,
  onPress,
  variant = 'primary',
  disabled = false,
  loading = false,
  iconName,
  fullWidth = false,
  accessibilityLabel,
  accessibilityHint,
  style,
}: PillButtonProps) {
  const { preview } = useApp();
  const theme = useTheme(preview.themeOverride);

  const isDisabled = disabled || loading;

  let backgroundColor = theme.colors.accent;
  let textColor = theme.colors.textOnAccent;
  let borderColor = 'transparent';
  let borderWidth = 0;

  switch (variant) {
    case 'secondary':
      backgroundColor = theme.colors.accentSoft;
      textColor = theme.colors.accent;
      break;
    case 'outline':
      backgroundColor = 'transparent';
      textColor = theme.colors.text;
      borderColor = theme.colors.border;
      borderWidth = 1.5;
      break;
    case 'danger':
      backgroundColor = theme.colors.dangerBg;
      textColor = theme.colors.dangerText;
      break;
    case 'ghost':
      backgroundColor = 'transparent';
      textColor = theme.colors.accent;
      break;
    case 'primary':
    default:
      break;
  }

  if (isDisabled) {
    backgroundColor =
      variant === 'ghost' ? 'transparent' : theme.colors.neutralBg;
    textColor = theme.colors.neutralText;
    borderColor = variant === 'outline' ? theme.colors.border : 'transparent';
  }

  return (
    <Pressable
      onPress={onPress}
      disabled={isDisabled}
      accessibilityRole="button"
      accessibilityLabel={accessibilityLabel ?? label}
      accessibilityHint={accessibilityHint}
      accessibilityState={{ disabled: isDisabled, busy: loading }}
      style={({ pressed }) => [
        styles.button,
        {
          minHeight: theme.minTouchTarget,
          minWidth: theme.minTouchTarget,
          backgroundColor,
          borderColor: variant === 'ghost' ? 'transparent' : theme.colors.border,
          borderWidth: variant === 'ghost' ? 0 : 2.5,
          borderRadius: theme.radii.pill,
          paddingHorizontal: theme.spacing.md,
          alignSelf: fullWidth ? 'stretch' : 'flex-start',
        },
        variant !== 'ghost' && !isDisabled && theme.cardShadow,
        pressed && !isDisabled && { transform: [{ translateX: 2 }, { translateY: 2 }] },
        style,
      ]}
    >
      {loading ? (
        <ActivityIndicator size="small" color={textColor} />
      ) : (
        <View style={styles.content}>
          {iconName ? (
            <Ionicons
              name={iconName}
              size={18}
              color={textColor}
              style={styles.icon}
              accessibilityElementsHidden
              importantForAccessibility="no"
            />
          ) : null}
          <Text
            style={[theme.typography.label, { color: textColor }]}
            numberOfLines={2}
          >
            {label}
          </Text>
        </View>
      )}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  button: {
    justifyContent: 'center',
    alignItems: 'center',
    paddingVertical: 12,
  },
  content: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
  },
  icon: {
    marginRight: 8,
  },
});
