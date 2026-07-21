package controller

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	imagesv1 "kiln/api/v1"
)

const upstreamCheckInterval = 1 * time.Hour

type ImageReconciler struct {
	client.Client
	Scheme         *runtime.Scheme
	PushAddr       string
	PullAddr       string
	BuildNamespace string
}

func (r *ImageReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := log.FromContext(ctx)

	var img imagesv1.Image
	if err := r.Get(ctx, req.NamespacedName, &img); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	dockerfile := generateDockerfile(&img)
	cHash := contentHash(dockerfile)

	baseDigest := img.Status.BaseDigest
	if img.Spec.AutoRebuild && img.Status.Phase != imagesv1.PhaseBuilding && shouldCheckUpstream(&img) {
		log.Info("checking upstream digest", "from", img.Spec.From)
		if digest, err := getUpstreamDigest(ctx, img.Spec.From); err != nil {
			log.Error(err, "upstream check failed")
		} else {
			baseDigest = digest
		}
		now := metav1.Now()
		img.Status.LastChecked = &now
		if err := r.Status().Update(ctx, &img); err != nil {
			return ctrl.Result{}, err
		}
	}

	tag := effectiveTag(dockerfile, baseDigest)
	imageRef := fmt.Sprintf("%s/%s:%s", r.PullAddr, img.Name, tag)

	if cHash == img.Status.ContentHash && baseDigest == img.Status.BaseDigest {
		switch img.Status.Phase {
		case imagesv1.PhaseReady:
			if img.Spec.AutoRebuild {
				return ctrl.Result{RequeueAfter: timeUntilNextCheck(&img)}, nil
			}
			return ctrl.Result{}, nil
		case imagesv1.PhaseFailed:
			return ctrl.Result{RequeueAfter: 5 * time.Minute}, nil
		}
	}

	jobName := buildJobName(img.Name)
	var job batchv1.Job
	jobFound := true
	if err := r.Get(ctx, types.NamespacedName{Name: jobName, Namespace: r.BuildNamespace}, &job); err != nil {
		if !errors.IsNotFound(err) {
			return ctrl.Result{}, err
		}
		jobFound = false
	}

	staleJob := jobFound && img.Status.ContentHash != "" &&
		(cHash != img.Status.ContentHash || baseDigest != img.Status.BaseDigest)
	if staleJob {
		log.Info("spec or base changed during build, restarting")
		r.cleanupBuild(ctx, &job)
		jobFound = false
	}

	if jobFound {
		return r.handleExistingJob(ctx, &img, &job, cHash, baseDigest, imageRef)
	}

	pushRef := fmt.Sprintf("%s/%s:%s", r.PushAddr, img.Name, tag)
	pushLatest := fmt.Sprintf("%s/%s:latest", r.PushAddr, img.Name)
	return r.startBuild(ctx, &img, jobName, dockerfile, cHash, baseDigest, imageRef, pushRef, pushLatest)
}

func (r *ImageReconciler) handleExistingJob(ctx context.Context, img *imagesv1.Image, job *batchv1.Job, cHash, baseDigest, imageRef string) (ctrl.Result, error) {
	log := log.FromContext(ctx)

	if job.Status.Succeeded > 0 {
		log.Info("build succeeded", "image", imageRef)
		now := metav1.Now()
		img.Status.Phase = imagesv1.PhaseReady
		img.Status.Image = imageRef
		img.Status.ContentHash = cHash
		img.Status.BaseDigest = baseDigest
		img.Status.LastBuild = &now
		img.Status.Message = ""
		if err := r.Status().Update(ctx, img); err != nil {
			return ctrl.Result{}, err
		}
		r.cleanupBuild(ctx, job)
		if img.Spec.AutoRebuild {
			return ctrl.Result{RequeueAfter: upstreamCheckInterval}, nil
		}
		return ctrl.Result{}, nil
	}

	if isJobFailed(job) {
		log.Info("build failed", "job", job.Name)
		img.Status.Phase = imagesv1.PhaseFailed
		img.Status.Message = "build job failed"
		img.Status.ContentHash = cHash
		img.Status.BaseDigest = baseDigest
		if err := r.Status().Update(ctx, img); err != nil {
			return ctrl.Result{}, err
		}
		r.cleanupBuild(ctx, job)
		return ctrl.Result{RequeueAfter: 5 * time.Minute}, nil
	}

	return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
}

func (r *ImageReconciler) startBuild(ctx context.Context, img *imagesv1.Image, jobName, dockerfile, cHash, baseDigest, imageRef, pushRef, pushLatest string) (ctrl.Result, error) {
	log := log.FromContext(ctx)
	log.Info("starting build", "image", imageRef)

	img.Status.Phase = imagesv1.PhaseBuilding
	img.Status.Message = ""
	if err := r.Status().Update(ctx, img); err != nil {
		return ctrl.Result{}, err
	}

	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      jobName,
			Namespace: r.BuildNamespace,
		},
		Data: map[string]string{
			"Dockerfile": dockerfile,
		},
	}
	if err := ctrl.SetControllerReference(img, cm, r.Scheme); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.Create(ctx, cm); err != nil && !errors.IsAlreadyExists(err) {
		return ctrl.Result{}, err
	}

	job := kanikoJob(jobName, r.BuildNamespace, []string{pushRef, pushLatest})
	if err := ctrl.SetControllerReference(img, &job, r.Scheme); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.Create(ctx, &job); err != nil && !errors.IsAlreadyExists(err) {
		return ctrl.Result{}, err
	}

	return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
}

func (r *ImageReconciler) cleanupBuild(ctx context.Context, job *batchv1.Job) {
	prop := metav1.DeletePropagationBackground
	r.Delete(ctx, job, &client.DeleteOptions{PropagationPolicy: &prop})
	r.Delete(ctx, &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: job.Name, Namespace: job.Namespace},
	})
}

func (r *ImageReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&imagesv1.Image{}).
		Owns(&batchv1.Job{}).
		Complete(r)
}

func shouldCheckUpstream(img *imagesv1.Image) bool {
	if img.Status.LastChecked == nil {
		return true
	}
	return time.Since(img.Status.LastChecked.Time) >= upstreamCheckInterval
}

func timeUntilNextCheck(img *imagesv1.Image) time.Duration {
	if img.Status.LastChecked == nil {
		return 0
	}
	remaining := upstreamCheckInterval - time.Since(img.Status.LastChecked.Time)
	if remaining < 0 {
		return 0
	}
	return remaining
}

func generateDockerfile(img *imagesv1.Image) string {
	var b strings.Builder
	fmt.Fprintf(&b, "FROM %s\n", img.Spec.From)
	for _, inst := range img.Spec.Instructions {
		fmt.Fprintf(&b, "%s\n", inst)
	}
	return b.String()
}

func contentHash(content string) string {
	h := sha256.Sum256([]byte(content))
	return fmt.Sprintf("%x", h)
}

func effectiveTag(dockerfile, baseDigest string) string {
	return contentHash(dockerfile + baseDigest)[:12]
}

func isJobFailed(job *batchv1.Job) bool {
	for _, c := range job.Status.Conditions {
		if c.Type == batchv1.JobFailed && c.Status == "True" {
			return true
		}
	}
	return false
}

func buildJobName(imageName string) string {
	return fmt.Sprintf("image-build-%s", imageName)
}

func kanikoJob(name, namespace string, destinations []string) batchv1.Job {
	backoffLimit := int32(3)

	args := []string{
		"--dockerfile=/workspace/Dockerfile",
		"--context=dir:///workspace",
		"--insecure",
		"--cache=false",
	}
	for _, dest := range destinations {
		args = append(args, "--destination="+dest)
	}

	return batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
		},
		Spec: batchv1.JobSpec{
			BackoffLimit: &backoffLimit,
			Template: corev1.PodTemplateSpec{
				Spec: corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyNever,
					Containers: []corev1.Container{{
						Name:  "kaniko",
						Image: "registry.gitlab.com/gitlab-ci-utils/container-images/kaniko:debug",
						Args:  args,
						VolumeMounts: []corev1.VolumeMount{{
							Name:      "dockerfile",
							MountPath: "/workspace",
						}},
					}},
					Volumes: []corev1.Volume{{
						Name: "dockerfile",
						VolumeSource: corev1.VolumeSource{
							ConfigMap: &corev1.ConfigMapVolumeSource{
								LocalObjectReference: corev1.LocalObjectReference{
									Name: name,
								},
							},
						},
					}},
				},
			},
		},
	}
}
