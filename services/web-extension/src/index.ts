import { useGettext } from 'vue3-gettext'
import {
  ApplicationInformation,
  ActionExtension,
  defineWebApplication,
  FileAction,
  FileActionOptions,
  useLoadingService,
  useMessages,
  useModals
} from '@opencloud-eu/web-pkg'
import { computed, unref } from 'vue'
import ShareWithClassModal from './components/ShareWithClassModal.vue'

const applicationId = 'classes'

interface PreviewResponse {
  class_file: string
  students: string[]
  student_count: number
  suggested_task_name: string
}

export default defineWebApplication({
  setup({ applicationConfig }) {
    const { $gettext } = useGettext()
    const loadingService = useLoadingService()
    const { showMessage, showErrorMessage } = useMessages()
    const { dispatchModal } = useModals()

    const classesApiUrl = applicationConfig?.classesApiUrl || 'https://classes.brandis.eu/api/v1/classes'

    const fetchPreview = async (storageId: string, resourcePath: string): Promise<PreviewResponse> => {
      let response: Response
      try {
        response = await fetch(`${classesApiUrl}/preview`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ storage_id: storageId, resource_path: resourcePath })
        })
      } catch (e: any) {
        throw new Error(`Netzwerkfehler: ${e.message || 'Server nicht erreichbar'}`)
      }
      if (!response.ok) {
        let errorMsg = `HTTP ${response.status}`
        try {
          const error = await response.json()
          errorMsg = error.error || error.message || errorMsg
        } catch {
          // JSON parse failed, use status
        }
        throw new Error(`Preview fehlgeschlagen: ${errorMsg}`)
      }
      return response.json()
    }

    const createShares = async (storageId: string, resourcePath: string, title: string, expirationHours: number) => {
      let response: Response
      try {
        response = await fetch(`${classesApiUrl}/share`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ storage_id: storageId, resource_path: resourcePath, title, expiration_hours: expirationHours })
        })
      } catch (e: any) {
        throw new Error(`Netzwerkfehler: ${e.message || 'Server nicht erreichbar'}`)
      }
      if (!response.ok) {
        let errorMsg = `HTTP ${response.status}`
        try {
          const error = await response.json()
          errorMsg = error.error || error.message || errorMsg
        } catch {
          // JSON parse failed, use status
        }
        throw new Error(`Shares erstellen fehlgeschlagen: ${errorMsg}`)
      }
      return response.json()
    }

    const handler = async ({ resources }: FileActionOptions) => {
      const resource = resources[0]
      const storageId = resource.storageId || ''
      const resourcePath = resource.path

      try {
        const preview = await fetchPreview(storageId, resourcePath)
        dispatchModal({
          title: 'Share with Class',
          customComponent: ShareWithClassModal,
          customComponentAttrs: () => ({
            preview,
            storageId,
            resourcePath,
            onConfirm: async (title: string, expirationHours: number) => {
              try {
                const result = await createShares(storageId, resourcePath, title, expirationHours)
                showMessage({
                  title: 'Shares created',
                  desc: `${result.student_count} students can now access their folders`
                })
              } catch (error: any) {
                showErrorMessage({
                  title: 'Fehler beim Erstellen',
                  desc: error.message || String(error),
                  errors: [error]
                })
              }
            }
          }),
          hideConfirmButton: true
        })
      } catch (error: any) {
        showErrorMessage({
          title: 'Kann nicht an Klasse verteilen',
          desc: error.message || String(error),
          errors: [error]
        })
      }
    }

    // App info - like ucm-viewer
    const appInfo: ApplicationInformation = {
      name: 'Classes',
      id: applicationId,
      icon: 'group',
      color: '#4CAF50'
    }

    // Action for context menu - exactly like ucm-viewer
    const shareWithClassAction = computed<FileAction>(() => {
      return {
        name: 'share-with-class',
        icon: 'group',
        category: 'share',
        label: () => $gettext('Verteile an Klasse'),
        handler: (args: FileActionOptions) => loadingService.addTask(() => handler(args)),
        isVisible: ({ resources }) => {
          if (resources.length !== 1) return false
          const resource = resources[0]
          return resource.isFolder === true
        },
        componentType: 'button',
        class: 'oc-files-actions-share-with-class'
      }
    })

    const actionExtension = computed<ActionExtension>(() => {
      return {
        id: 'com.github.opencloud-eu.classes.share-with-class',
        type: 'action',
        extensionPointIds: ['global.files.context-actions'],
        action: unref(shareWithClassAction)
      }
    })

    return {
      appInfo,
      extensions: computed(() => [unref(actionExtension)])
    }
  }
})
