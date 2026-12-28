import React, { useEffect, useRef, useState } from 'react';
import {
  KeyboardAvoidingView,
  Platform,
  Pressable,
  ScrollView,
  StyleSheet,
  Switch,
  Text,
  TextInput,
  View,
} from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { Ionicons } from '@expo/vector-icons';
import { ConfirmModal } from '../components/ConfirmModal';
import { PillButton } from '../components/PillButton';
import { WarmCard } from '../components/WarmCard';
import { useApp } from '../context/AppContext';
import { LANGUAGE_OPTIONS } from '../data/mockData';
import { useTheme } from '../hooks/useTheme';

export function ProfileScreen() {
  const {
    user,
    blockedUsers,
    preview,
    updateProfile,
    unblockUser,
    logOut,
    deleteAccount,
    setPreviewFlag,
    resetSafetyTip,
  } = useApp();
  const theme = useTheme(preview.themeOverride);

  const [displayName, setDisplayName] = useState(user?.display_name ?? '');
  const [bio, setBio] = useState(user?.bio ?? '');
  const [languages, setLanguages] = useState<string[]>(user?.languages ?? ['English']);
  const [savedNotice, setSavedNotice] = useState<string | null>(null);
  const [showBlocked, setShowBlocked] = useState(false);
  const [showDeleteConfirm, setShowDeleteConfirm] = useState(false);
  const [showPreviewControls, setShowPreviewControls] = useState(false);
  const savedTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    return () => {
      if (savedTimerRef.current) {
        clearTimeout(savedTimerRef.current);
      }
    };
  }, []);

  useEffect(() => {
    if (user) {
      setDisplayName(user.display_name);
      setBio(user.bio);
      setLanguages(user.languages);
    }
  }, [user]);

  const toggleLanguage = (lang: string) => {
    setLanguages((prev) =>
      prev.includes(lang)
        ? prev.length > 1
          ? prev.filter((item) => item !== lang)
          : prev
        : [...prev, lang]
    );
  };

  const handleSave = () => {
    updateProfile({
      display_name: displayName,
      bio,
      languages,
    });
    setSavedNotice('Profile saved.');
    if (savedTimerRef.current) {
      clearTimeout(savedTimerRef.current);
    }
    savedTimerRef.current = setTimeout(() => setSavedNotice(null), 2500);
  };

  if (!user) return null;

  return (
    <SafeAreaView
      style={[styles.safe, { backgroundColor: theme.colors.background }]}
      edges={['top']}
    >
      <KeyboardAvoidingView
        behavior={Platform.OS === 'ios' ? 'padding' : undefined}
        style={styles.flex}
      >
        <ScrollView
          contentContainerStyle={[styles.scroll, { padding: theme.spacing.sm }]}
          keyboardShouldPersistTaps="handled"
        >
          <View style={styles.header}>
            <View
              style={[
                styles.avatar,
                { backgroundColor: theme.colors.accentSoft },
              ]}
              accessibilityElementsHidden
              importantForAccessibility="no"
            >
              <Text style={[theme.typography.sectionTitle, { color: theme.colors.accent }]}>
                {user.initials}
              </Text>
            </View>
            <View style={styles.flex}>
              <Text style={[theme.typography.screenTitle, { color: theme.colors.text }]}>
                Profile
              </Text>
              <Text style={[theme.typography.caption, { color: theme.colors.textSecondary }]}>
                {user.email}
              </Text>
            </View>
          </View>

          {savedNotice ? (
            <WarmCard muted style={{ marginTop: theme.spacing.sm }}>
              <View style={styles.rowCenter}>
                <Ionicons
                  name="checkmark-circle-outline"
                  size={18}
                  color={theme.colors.successText}
                  style={{ marginRight: 8 }}
                />
                <Text style={[theme.typography.body, { color: theme.colors.text }]}>
                  {savedNotice}
                </Text>
              </View>
            </WarmCard>
          ) : null}

          {/* Edit Profile */}
          <WarmCard style={{ marginTop: theme.spacing.sm }}>
            <Text style={[theme.typography.sectionTitle, { color: theme.colors.text }]}>
              About you
            </Text>

            <Text
              style={[
                theme.typography.label,
                { color: theme.colors.text, marginTop: theme.spacing.sm },
              ]}
            >
              Display name
            </Text>
            <TextInput
              value={displayName}
              onChangeText={setDisplayName}
              placeholder="Your name"
              placeholderTextColor={theme.colors.textSecondary}
              style={[
                theme.typography.body,
                styles.input,
                {
                  color: theme.colors.text,
                  backgroundColor: theme.colors.background,
                  borderColor: theme.colors.border,
                  borderRadius: theme.radii.input,
                  minHeight: theme.minTouchTarget,
                },
              ]}
              accessibilityLabel="Display name"
            />

            <Text
              style={[
                theme.typography.label,
                { color: theme.colors.text, marginTop: theme.spacing.sm },
              ]}
            >
              Bio
            </Text>
            <TextInput
              value={bio}
              onChangeText={setBio}
              placeholder="A gentle intro for hosts and fellow members"
              placeholderTextColor={theme.colors.textSecondary}
              multiline
              style={[
                theme.typography.body,
                styles.input,
                styles.multiline,
                {
                  color: theme.colors.text,
                  backgroundColor: theme.colors.background,
                  borderColor: theme.colors.border,
                  borderRadius: theme.radii.input,
                },
              ]}
              accessibilityLabel="Bio"
            />

            <Text
              style={[
                theme.typography.label,
                { color: theme.colors.text, marginTop: theme.spacing.sm },
              ]}
            >
              Languages
            </Text>
            <View style={styles.chipRow}>
              {LANGUAGE_OPTIONS.map((lang) => {
                const selected = languages.includes(lang);
                return (
                  <Pressable
                    key={lang}
                    onPress={() => toggleLanguage(lang)}
                    accessibilityRole="checkbox"
                    accessibilityState={{ checked: selected }}
                    style={[
                      styles.chip,
                      {
                        minHeight: theme.minTouchTarget,
                        borderRadius: theme.radii.pill,
                        backgroundColor: selected
                          ? theme.colors.accentSoft
                          : theme.colors.background,
                        borderColor: selected
                          ? theme.colors.accent
                          : theme.colors.border,
                      },
                    ]}
                  >
                    <Text
                      style={[
                        theme.typography.caption,
                        { color: selected ? theme.colors.accent : theme.colors.text },
                      ]}
                    >
                      {lang}
                    </Text>
                  </Pressable>
                );
              })}
            </View>

            <PillButton
              label="Save"
              onPress={handleSave}
              fullWidth
              style={{ marginTop: theme.spacing.md }}
            />
          </WarmCard>

          {/* Blocked users */}
          <WarmCard style={{ marginTop: theme.spacing.sm }}>
            <Pressable
              onPress={() => setShowBlocked((v) => !v)}
              accessibilityRole="button"
              accessibilityState={{ expanded: showBlocked }}
              style={[styles.rowBetween, { minHeight: theme.minTouchTarget }]}
            >
              <View style={styles.rowCenter}>
                <Ionicons
                  name="ban-outline"
                  size={20}
                  color={theme.colors.text}
                  style={{ marginRight: 10 }}
                />
                <Text style={[theme.typography.label, { color: theme.colors.text }]}>
                  Blocked users ({blockedUsers.length})
                </Text>
              </View>
              <Ionicons
                name={showBlocked ? 'chevron-up' : 'chevron-down'}
                size={20}
                color={theme.colors.textSecondary}
              />
            </Pressable>

            {showBlocked ? (
              <View style={{ marginTop: theme.spacing.xs }}>
                {blockedUsers.length === 0 ? (
                  <Text style={[theme.typography.caption, { color: theme.colors.textSecondary }]}>
                    You haven’t blocked anyone.
                  </Text>
                ) : (
                  blockedUsers.map((entry) => (
                    <View
                      key={entry.id}
                      style={[
                        styles.blockedRow,
                        {
                          borderTopColor: theme.colors.border,
                          minHeight: theme.minTouchTarget,
                        },
                      ]}
                    >
                      <Text style={[theme.typography.body, styles.flex, { color: theme.colors.text }]}>
                        {entry.user.display_name}
                      </Text>
                      <PillButton
                        label="Unblock"
                        variant="outline"
                        onPress={() => unblockUser(entry.user.id)}
                      />
                    </View>
                  ))
                )}
              </View>
            ) : null}
          </WarmCard>

          {/* Account actions */}
          <WarmCard style={{ marginTop: theme.spacing.sm }}>
            <PillButton
              label="Log out"
              variant="outline"
              iconName="log-out-outline"
              onPress={logOut}
              fullWidth
            />
            <PillButton
              label="Delete account"
              variant="danger"
              iconName="trash-outline"
              onPress={() => setShowDeleteConfirm(true)}
              fullWidth
              style={{ marginTop: theme.spacing.xs }}
            />
          </WarmCard>

          {/* Clean appearance toggle (removed QA demo controls) */}
          <WarmCard style={{ marginTop: theme.spacing.sm }}>
            <View style={styles.switchRow}>
              <Text style={[theme.typography.body, styles.flex, { color: theme.colors.text }]}>
                Dark mode
              </Text>
              <Switch
                value={preview.themeOverride === 'dark'}
                onValueChange={(v) =>
                  setPreviewFlag('themeOverride', v ? 'dark' : 'light')
                }
                trackColor={{ true: theme.colors.accent }}
                accessibilityLabel="Dark mode"
              />
            </View>
          </WarmCard>
        </ScrollView>
      </KeyboardAvoidingView>

      <ConfirmModal
        visible={showDeleteConfirm}
        title="Delete your account?"
        body="Your profile and messages will be permanently removed, and any active meetups you host will be closed first. This cannot be undone."
        confirmLabel="Delete account"
        cancelLabel="Keep account"
        destructive
        onConfirm={() => {
          setShowDeleteConfirm(false);
          deleteAccount();
        }}
        onCancel={() => setShowDeleteConfirm(false)}
      />
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1 },
  flex: { flex: 1 },
  scroll: { paddingBottom: 36 },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 14,
  },
  avatar: {
    width: 56,
    height: 56,
    borderRadius: 28,
    alignItems: 'center',
    justifyContent: 'center',
  },
  input: {
    borderWidth: 1,
    paddingHorizontal: 14,
    paddingVertical: 10,
    marginTop: 6,
  },
  multiline: {
    minHeight: 88,
    textAlignVertical: 'top',
  },
  chipRow: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 8,
    marginTop: 8,
  },
  chip: {
    borderWidth: 1.5,
    paddingHorizontal: 14,
    justifyContent: 'center',
    alignItems: 'center',
  },
  rowCenter: {
    flexDirection: 'row',
    alignItems: 'center',
  },
  rowBetween: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
  },
  blockedRow: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingVertical: 10,
    borderTopWidth: StyleSheet.hairlineWidth,
  },
  switchRow: {
    flexDirection: 'row',
    alignItems: 'center',
    minHeight: 48,
  },
});
