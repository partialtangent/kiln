package v1

import "k8s.io/apimachinery/pkg/runtime"

func (in *Image) DeepCopyObject() runtime.Object {
	return in.DeepCopy()
}

func (in *Image) DeepCopy() *Image {
	if in == nil {
		return nil
	}
	out := new(Image)
	in.DeepCopyInto(out)
	return out
}

func (in *Image) DeepCopyInto(out *Image) {
	*out = *in
	out.TypeMeta = in.TypeMeta
	in.ObjectMeta.DeepCopyInto(&out.ObjectMeta)
	in.Spec.DeepCopyInto(&out.Spec)
	in.Status.DeepCopyInto(&out.Status)
}

func (in *ImageSpec) DeepCopyInto(out *ImageSpec) {
	*out = *in
	if in.Instructions != nil {
		out.Instructions = make([]string, len(in.Instructions))
		copy(out.Instructions, in.Instructions)
	}
}

func (in *ImageStatus) DeepCopyInto(out *ImageStatus) {
	*out = *in
	if in.LastBuild != nil {
		out.LastBuild = in.LastBuild.DeepCopy()
	}
	if in.LastChecked != nil {
		out.LastChecked = in.LastChecked.DeepCopy()
	}
}

func (in *ImageList) DeepCopyObject() runtime.Object {
	return in.DeepCopy()
}

func (in *ImageList) DeepCopy() *ImageList {
	if in == nil {
		return nil
	}
	out := new(ImageList)
	in.DeepCopyInto(out)
	return out
}

func (in *ImageList) DeepCopyInto(out *ImageList) {
	*out = *in
	out.TypeMeta = in.TypeMeta
	in.ListMeta.DeepCopyInto(&out.ListMeta)
	if in.Items != nil {
		out.Items = make([]Image, len(in.Items))
		for i := range in.Items {
			in.Items[i].DeepCopyInto(&out.Items[i])
		}
	}
}
