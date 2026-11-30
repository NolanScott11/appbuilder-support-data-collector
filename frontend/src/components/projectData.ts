import type { Component } from "svelte";
import type { ProjectInfo } from "../../bindings/github.com/sillsdev/appbuilder-support-data-collector";
import { m } from "../lib/paraglide/messages.js";
import TopicAnalyticsIcon from "../lib/icons/TopicAnalyticsIcon.svelte";
import TopicAndroidIcon from "../lib/icons/TopicAndroidIcon.svelte";
import TopicAppIcon from "../lib/icons/TopicAppIcon.svelte";
import TopicContentsIcon from "../lib/icons/TopicContentsIcon.svelte";
import TopicDocumentsIcon from "../lib/icons/TopicDocumentsIcon.svelte";
import TopicFirebaseIcon from "../lib/icons/TopicFirebaseIcon.svelte";
import TopicFormattingIcon from "../lib/icons/TopicFormattingIcon.svelte";
import TopicImageIcon from "../lib/icons/TopicImageIcon.svelte";
import TopicIosIcon from "../lib/icons/TopicIosIcon.svelte";

export type ProjectDataItemId =
  | "projectConfiguration"
  | "projectContent"
  | "mediaResources"
  | "customFiles"
  | "firebaseConfiguration"
  | "analyticsConfiguration"
  | "iosSigning"
  | "androidSigning"
  | "buildDiagnostics";

export type ProjectDataSelection = Record<ProjectDataItemId, boolean>;

export interface ProjectDataItem {
  id: ProjectDataItemId;
  title: () => string;
  description: () => string;
  sensitiveNote?: () => string;
  icon: Component;
  excluded?: boolean;
  fileName(project: ProjectInfo): string | undefined;
  isAvailable(project: ProjectInfo): boolean;
}

/** MVP project data categories requested for support investigations. */
export const projectDataItems: ProjectDataItem[] = [
  {
    id: "projectConfiguration",
    title: m.project_data_configuration_title,
    description: m.project_data_configuration_description,
    sensitiveNote: m.project_data_configuration_sensitive_note,
    icon: TopicAppIcon,
    fileName: (project) => project.appDefFileName || undefined,
    isAvailable: (project) => Boolean(project.appDefFileName),
  },
  {
    id: "projectContent",
    title: m.project_data_content_title,
    description: m.project_data_content_description,
    sensitiveNote: m.project_data_content_sensitive_note,
    icon: TopicContentsIcon,
    fileName: (project) => project.contentFolderName || undefined,
    isAvailable: (project) => Boolean(project.name && project.contentFolderName),
  },
  /*
    {
      id: "mediaResources",
      title: m.project_data_media_title,
      description: m.project_data_media_description,
      icon: TopicImageIcon,
      fileName: () => undefined, // TODO: <name>_data/audio/
      isAvailable: () => false,
    },
    {
      id: "customFiles",
      title: m.project_data_custom_title,
      description: m.project_data_custom_description,
      icon: TopicFormattingIcon,
      fileName: () => undefined,
      isAvailable: () => false,
    },
    {
      id: "firebaseConfiguration",
      title: m.project_data_firebase_title,
      description: m.project_data_firebase_description,
      sensitiveNote: m.project_data_firebase_sensitive_note,
      icon: TopicFirebaseIcon,
      fileName: () => undefined, // TODO: <name>_data/firebase
      isAvailable: () => false,
    },
    {
      id: "analyticsConfiguration",
      title: m.project_data_analytics_title,
      description: m.project_data_analytics_description,
      sensitiveNote: m.project_data_analytics_sensitive_note,
      icon: TopicAnalyticsIcon,
      fileName: () => undefined,
      isAvailable: () => false,
    },
    {
      id: "iosSigning",
      title: m.project_data_ios_title,
      description: m.project_data_ios_description,
      sensitiveNote: m.project_data_ios_sensitive_note,
      icon: TopicIosIcon,
      fileName: () => undefined,
      isAvailable: () => false,
    },
    {
      id: "androidSigning",
      title: m.project_data_android_title,
      description: m.project_data_android_description,
      icon: TopicAndroidIcon,
      excluded: true,
      fileName: () => undefined,
      isAvailable: () => false,
    },
    {
      id: "buildDiagnostics",
      title: m.project_data_build_title,
      description: m.project_data_build_description,
      icon: TopicDocumentsIcon,
      fileName: () => undefined, // TODO: App Builder settings folder for build logs
      isAvailable: () => false,
    },
  */
];

export function getSelectedProjectDataItems(
  selection: ProjectDataSelection,
  project: ProjectInfo | undefined,
): ProjectDataItem[] {
  if (!project) {
    return [];
  }
  return projectDataItems.filter(
    (item) => !item.excluded && selection[item.id] && item.isAvailable(project),
  );
}
