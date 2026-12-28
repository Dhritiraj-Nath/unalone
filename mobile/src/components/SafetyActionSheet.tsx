import React, { useState } from 'react';
import {
  Modal,
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
} from 'react-native';
import { Ionicons } from '@expo/vector-icons';
import { useApp } from '../context/AppContext';
import { REPORT_REASONS } from '../data/mockData';
import { useReducedMotion } from '../hooks/useReducedMotion';
import { useTheme } from '../hooks/useTheme';
import { PublicUser, ReportReason } from '../types/unalone';
import { PillButton } from './PillButton';

interface SafetyActionSheetProps {
  visible: boolean;
  targetUser: PublicUser | null;
  meetupId?: string;
  targetType?: 'user' | 'message' | 'meetup';
  targetId?: string;
  onClose: () => void;
  onActionDone?: (message: string) => void;
}

/**
 * Reachable from profiles, participant lists, and chat messages
 * so Report and Block are always easy to find (docs/ui-ux-spec.md §7).
 */
export function SafetyActionSheet({
  visible,
  targetUser,
  meetupId,
  targetType = 'user',
  targetId,
  onClose,
  onActionDone,
}: SafetyActionSheetProps) {
  const { preview, blockUser, submitReport, isUserBlocked } = useApp();
  const theme = useTheme(preview.themeOverride);
  const reducedMotion = useReducedMotion();
  const [step, setStep] = useState<'menu' | 'report' | 'block'>('menu');
  const [reason, setReason] = useState<ReportReason>('unsafe_behavior');
  const [details, setDetails] = useState('');

  const resetAndClose = () => {
    setStep('menu');
    setDetails('');
    setReason('unsafe_behavior');
    onClose();
  };

  if (!targetUser) return null;

  const alreadyBlocked = isUserBlocked(targetUser.id);

  const handleSubmitReport = () => {
    submitReport({
      target_type: targetType,
      target_id: targetId ?? targetUser.id,
      reported_user_id: targetUser.id,
      meetup_id: meetupId,
      reason,
      details: details.trim() || undefined,
    });
    resetAndClose();
    onActionDone?.(
      'Thanks for letting us know. A moderator will review this report privately.'
    );
  };

  const handleConfirmBlock = () => {
    blockUser(targetUser);
    resetAndClose();
    onActionDone?.(
      `${targetUser.display_name} has been blocked. You won’t see each other in discovery, requests, or chat.`
    );
  };

  return (
    <Modal
      visible={visible}
      transparent
      animationType={reducedMotion ? 'none' : 'slide'}
      onRequestClose={resetAndClose}
    >
      <View style={styles.root}>
        <Pressable
          style={[styles.backdrop, { backgroundColor: theme.colors.overlay }]}
          onPress={resetAndClose}
          accessibilityRole="button"
          accessibilityLabel="Close safety options"
        />
        <View
          accessibilityViewIsModal
          style={[
            styles.sheet,
            {
              backgroundColor: theme.colors.card,
              borderTopLeftRadius: theme.radii.card,
              borderTopRightRadius: theme.radii.card,
              padding: theme.spacing.md,
            },
          ]}
        >
          <View style={styles.handleWrap}>
            <View
              style={[
                styles.handle,
                { backgroundColor: theme.colors.border },
              ]}
            />
          </View>

          {step === 'menu' ? (
            <View>
              <Text
                style={[
                  theme.typography.sectionTitle,
                  { color: theme.colors.text, marginBottom: theme.spacing.tight },
                ]}
              >
                Safety options for {targetUser.display_name}
              </Text>
              <Text
                style={[
                  theme.typography.caption,
                  { color: theme.colors.textSecondary, marginBottom: theme.spacing.sm },
                ]}
              >
                Reports stay private and are reviewed by a human moderator.
              </Text>

              <Pressable
                onPress={() => setStep('report')}
                accessibilityRole="button"
                accessibilityLabel={`Report ${targetUser.display_name}`}
                style={[
                  styles.optionRow,
                  {
                    minHeight: theme.minTouchTarget,
                    borderBottomColor: theme.colors.border,
                  },
                ]}
              >
                <Ionicons
                  name="flag-outline"
                  size={22}
                  color={theme.colors.text}
                  style={styles.optionIcon}
                />
                <View style={styles.optionText}>
                  <Text style={[theme.typography.body, { color: theme.colors.text }]}>
                    Report {targetUser.display_name}
                  </Text>
                  <Text style={[theme.typography.caption, { color: theme.colors.textSecondary }]}>
                    Share a concern privately with moderators
                  </Text>
                </View>
                <Ionicons name="chevron-forward" size={18} color={theme.colors.textSecondary} />
              </Pressable>

              <Pressable
                onPress={() => setStep('block')}
                disabled={alreadyBlocked}
                accessibilityRole="button"
                accessibilityLabel={
                  alreadyBlocked
                    ? `${targetUser.display_name} is already blocked`
                    : `Block ${targetUser.display_name}`
                }
                style={[
                  styles.optionRow,
                  {
                    minHeight: theme.minTouchTarget,
                    borderBottomWidth: 0,
                    opacity: alreadyBlocked ? 0.5 : 1,
                  },
                ]}
              >
                <Ionicons
                  name="ban-outline"
                  size={22}
                  color={theme.colors.dangerText}
                  style={styles.optionIcon}
                />
                <View style={styles.optionText}>
                  <Text style={[theme.typography.body, { color: theme.colors.dangerText }]}>
                    {alreadyBlocked
                      ? `${targetUser.display_name} is blocked`
                      : `Block ${targetUser.display_name}`}
                  </Text>
                  <Text style={[theme.typography.caption, { color: theme.colors.textSecondary }]}>
                    Hide each other across discovery, requests, and chat
                  </Text>
                </View>
              </Pressable>

              <PillButton
                label="Close"
                variant="outline"
                onPress={resetAndClose}
                fullWidth
                style={{ marginTop: theme.spacing.sm }}
              />
            </View>
          ) : null}

          {step === 'report' ? (
            <ScrollView style={styles.scrollMax} keyboardShouldPersistTaps="handled">
              <Text
                style={[
                  theme.typography.sectionTitle,
                  { color: theme.colors.text, marginBottom: theme.spacing.tight },
                ]}
              >
                Report {targetUser.display_name}
              </Text>
              <Text
                style={[
                  theme.typography.caption,
                  { color: theme.colors.textSecondary, marginBottom: theme.spacing.sm },
                ]}
              >
                Choose what happened. Reports are reviewed by moderators and never treated as automatic proof.
              </Text>

              {REPORT_REASONS.map((item) => {
                const selected = reason === item.value;
                return (
                  <Pressable
                    key={item.value}
                    onPress={() => setReason(item.value)}
                    accessibilityRole="radio"
                    accessibilityState={{ checked: selected }}
                    style={[
                      styles.reasonRow,
                      {
                        minHeight: theme.minTouchTarget,
                        borderRadius: theme.radii.input,
                        borderColor: selected ? theme.colors.accent : theme.colors.border,
                        backgroundColor: selected
                          ? theme.colors.accentSoft
                          : theme.colors.background,
                      },
                    ]}
                  >
                    <Ionicons
                      name={selected ? 'radio-button-on' : 'radio-button-off'}
                      size={20}
                      color={selected ? theme.colors.accent : theme.colors.textSecondary}
                      style={{ marginRight: 10 }}
                    />
                    <Text style={[theme.typography.body, { color: theme.colors.text }]}>
                      {item.label}
                    </Text>
                  </Pressable>
                );
              })}

              <Text
                style={[
                  theme.typography.caption,
                  {
                    color: theme.colors.textSecondary,
                    marginTop: theme.spacing.sm,
                    marginBottom: theme.spacing.tight,
                  },
                ]}
              >
                Optional note (kept private)
              </Text>
              <TextInput
                value={details}
                onChangeText={setDetails}
                placeholder="Anything else moderators should know?"
                placeholderTextColor={theme.colors.textSecondary}
                multiline
                style={[
                  theme.typography.body,
                  styles.input,
                  {
                    backgroundColor: theme.colors.background,
                    borderColor: theme.colors.border,
                    color: theme.colors.text,
                    borderRadius: theme.radii.input,
                  },
                ]}
                accessibilityLabel="Optional report details"
              />

              <PillButton
                label="Send report"
                onPress={handleSubmitReport}
                fullWidth
                style={{ marginTop: theme.spacing.sm }}
              />
              <PillButton
                label="Back"
                variant="outline"
                onPress={() => setStep('menu')}
                fullWidth
                style={{ marginTop: theme.spacing.xs }}
              />
            </ScrollView>
          ) : null}

          {step === 'block' ? (
            <View>
              <Text
                style={[
                  theme.typography.sectionTitle,
                  { color: theme.colors.text, marginBottom: theme.spacing.xs },
                ]}
              >
                Block {targetUser.display_name}?
              </Text>
              <Text
                style={[
                  theme.typography.body,
                  { color: theme.colors.textSecondary, marginBottom: theme.spacing.md },
                ]}
              >
                Neither of you will see the other in meetup discovery, join requests, or chat. You can unblock them later from your Profile.
              </Text>
              <PillButton
                label={`Block ${targetUser.display_name}`}
                variant="danger"
                onPress={handleConfirmBlock}
                fullWidth
              />
              <PillButton
                label="Cancel"
                variant="outline"
                onPress={() => setStep('menu')}
                fullWidth
                style={{ marginTop: theme.spacing.xs }}
              />
            </View>
          ) : null}
        </View>
      </View>
    </Modal>
  );
}

const styles = StyleSheet.create({
  root: {
    flex: 1,
    justifyContent: 'flex-end',
  },
  backdrop: {
    ...StyleSheet.absoluteFill,
  },
  sheet: {
    maxHeight: '85%',
  },
  handleWrap: {
    alignItems: 'center',
    marginBottom: 16,
  },
  handle: {
    width: 40,
    height: 4,
    borderRadius: 2,
  },
  optionRow: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingVertical: 12,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  optionIcon: {
    marginRight: 12,
  },
  optionText: {
    flex: 1,
  },
  scrollMax: {
    maxHeight: 460,
  },
  reasonRow: {
    flexDirection: 'row',
    alignItems: 'center',
    borderWidth: 1.5,
    paddingHorizontal: 12,
    paddingVertical: 10,
    marginBottom: 8,
  },
  input: {
    borderWidth: 1,
    padding: 12,
    minHeight: 84,
    textAlignVertical: 'top',
  },
});
