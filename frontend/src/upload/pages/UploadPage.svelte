<script lang="ts">
  import { onDestroy } from "svelte";
  import { UploadService } from "../../../bindings/github.com/sillsdev/appbuilder-support-data-collector";
  import { getSelectedProjectDataItems } from "../../components/projectData";
  import { upload } from "../state.svelte";
  import { m } from "../../lib/paraglide/messages.js";

  let selectedItems = $derived(getSelectedProjectDataItems(upload.selectedProjectData, upload.project));
  let loading = $state(false);
  let error = $state("");
  let uploadError = $state("");
  let uploadPromise: ReturnType<typeof UploadService.UploadSupportData> | undefined;
  let granted = $derived(upload.accessGrantedFor !== "" && upload.accessGrantedFor === upload.uploadUrl.trim());

  export function canNext(): boolean {
    return granted && selectedItems.length > 0;
  }

  export function canBack(): boolean {
    return !loading;
  }

  function cancelActiveUpload(): void {
    const request = uploadPromise;
    uploadPromise = undefined;
    request?.cancel();
  }

  export function onCancel(): boolean {
    if (!uploadPromise) {
      return true;
    }
    uploadError = "upload_cancelled";
    cancelActiveUpload();
    return false;
  }

  onDestroy(cancelActiveUpload);

  export async function onNext(): Promise<boolean> {
    const project = upload.project;
    if (!project) {
      uploadError = "Project information is not available.";
      return false;
    }

    uploadError = "";
    const request = UploadService.UploadSupportData(
      project.folder,
      selectedItems.map((item) => item.id),
    );
    uploadPromise = request;
    try {
      await request;
      return true;
    } catch (e) {
      if (uploadError !== "upload_cancelled") {
        uploadError = e instanceof Error ? e.message : String(e);
      }
      if (uploadError === "upload_token_expired") {
        upload.accessGrantedFor = "";
      }
      return false;
    } finally {
      if (uploadPromise === request) {
        uploadPromise = undefined;
      }
    }
  }

  const uploadErrors: Record<string, () => string> = {
    upload_token_expired: m.upload_token_expired,
    upload_cancelled: m.upload_cancelled,
  };

  const accessErrors: Record<string, () => string> = {
    invalid_url: m.access_invalid_url,
    unreachable: m.access_unreachable,
    access_denied: m.access_denied,
    invalid_token: m.access_invalid_token,
  };

  async function getAccess(): Promise<void> {
    const requested = upload.uploadUrl.trim();
    loading = true;
    error = "";
    uploadError = "";
    upload.accessGrantedFor = "";
    try {
      await UploadService.GetUploadAccess(requested);
      if (upload.uploadUrl.trim() === requested) upload.accessGrantedFor = requested;
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      loading = false;
    }
  }
</script>

<div class="mb-5">
  <h2 class="text-lg font-semibold">{m.access_page_title()}</h2>
  <p class="mt-1 text-sm text-base-content/70">
    {m.access_page_subtitle()}
  </p>
</div>

<fieldset class="dy-fieldset">
  <legend class="dy-fieldset-legend">{m.upload_location()}</legend>
  <input
    class="dy-input w-full text-base"
    type="url"
    value={upload.uploadUrl}
    readonly
    aria-label={m.upload_location_aria()}
  />
</fieldset>

<section class="mt-5 rounded-box border border-base-300 bg-base-200 p-4">
  <h3 class="text-sm font-semibold">{m.upload_data_selected_title()}</h3>
  {#if selectedItems.length > 0}
    <ul class="mt-2 list-inside list-disc text-sm">
      {#each selectedItems as item (item.id)}
        <li>{upload.project ? item.fileName(upload.project) : ""}</li>
      {/each}
    </ul>
  {:else}
    <p class="mt-2 text-sm text-base-content/70">
      {m.upload_data_empty()}
    </p>
  {/if}
  <p class="mt-3 text-sm text-base-content/70">
    {m.upload_data_back_hint()}
  </p>
</section>

{#if uploadError}
  <p class="mt-4 text-sm text-error" role="alert">
    {uploadErrors[uploadError]?.() ?? uploadError}
  </p>
{/if}

<section class="mt-5 rounded-box border border-base-300 bg-base-200 p-4">
  <h3 class="text-sm font-semibold">{m.access_status()}</h3>
  {#if granted}
    <p class="mt-2 text-sm text-success">
      {m.access_granted()}
    </p>
  {:else}
    <p class="mt-2 text-sm {error ? 'text-error' : 'text-base-content/70'}">
      {(accessErrors[error] ?? m.access_not_granted)()}
    </p>
    <button class="dy-btn dy-btn-sm dy-btn-primary mt-4" disabled={loading} onclick={getAccess}>{m.get_access()}</button>
  {/if}
</section>
